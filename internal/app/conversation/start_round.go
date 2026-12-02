package conversation

import (
	"context"
	"net/netip"
	"time"

	"lunyu/internal/domain/conversation"
)

// StartRoundInput 是一次开轮请求。
type StartRoundInput struct {
	Owner          conversation.Owner
	ConversationID string
	RequestID      string
	Input          string
	Trigger        conversation.Trigger
	MentionSageID  *int
	// GuestIP 是网关注入的出口地址，只有游客请求需要。
	GuestIP netip.Addr
}

// StartRound 校验并驱动一轮私聊应答。
type StartRound struct {
	repository Repository
	sages      SageDirectory
	profiles   ProfileGate
	generator  Generator
	clock      Clock
	quota      RoundQuota
}

// NewStartRound 装配开轮用例。profiles 是账号的资料门槛，quota 是游客的次数闸门。
func NewStartRound(repository Repository, sages SageDirectory, profiles ProfileGate, generator Generator, clock Clock, quota RoundQuota) *StartRound {
	return &StartRound{
		repository: repository, sages: sages, profiles: profiles,
		generator: generator, clock: clock, quota: quota,
	}
}

// Execute 落库本轮与两条消息，把上游分片转成事件；流开始后的失败以事件收尾。
func (uc *StartRound) Execute(ctx context.Context, input StartRoundInput, sink EventSink) error {
	if input.Trigger != conversation.TriggerQuestion {
		return ErrUnsupportedTrigger
	}
	if input.RequestID == "" {
		return ErrInvalidInput
	}
	userInput := conversation.NormalizeInput(input.Input)
	if userInput == "" {
		return ErrInvalidInput
	}

	item, found, err := uc.repository.GetConversation(ctx, input.ConversationID)
	if err != nil {
		return err
	}
	if !found || !item.BelongsTo(input.Owner) {
		return ErrConversationNotFound
	}
	if item.Kind != conversation.KindSingle {
		return ErrUnsupportedKind
	}
	if item.SageID == nil {
		return ErrUnsupportedKind
	}
	sage, err := uc.sages.OnlineSage(ctx, *item.SageID)
	if err != nil {
		return err
	}

	if input.Owner.Type == conversation.OwnerAccount {
		completed, err := uc.profiles.ProfileCompleted(ctx, input.Owner.Key)
		if err != nil {
			return err
		}
		if !completed {
			return ErrProfileIncomplete
		}
	}

	if _, exists, err := uc.repository.FindRoundByRequestID(ctx, item.ID, input.RequestID); err != nil {
		return err
	} else if exists {
		return ErrRoundInProgress
	}
	if generating, err := uc.repository.HasGeneratingRound(ctx, item.ID); err != nil {
		return err
	} else if generating {
		return ErrRoundInProgress
	}
	if err := uc.quota.Consume(ctx, item, input.GuestIP); err != nil {
		return err
	}

	now := uc.clock.Now()
	round := conversation.Round{
		ID:             NewID(),
		ConversationID: item.ID,
		RequestID:      input.RequestID,
		Trigger:        input.Trigger,
		UserInput:      userInput,
		Status:         conversation.RoundGenerating,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	userMessage := conversation.Message{
		ID:             NewID(),
		ConversationID: item.ID,
		RoundID:        round.ID,
		Role:           conversation.RoleUser,
		Content:        userInput,
		Status:         conversation.MessageDone,
		CreatedAt:      now,
	}
	seat := 1
	reply := conversation.Message{
		ID:             NewID(),
		ConversationID: item.ID,
		RoundID:        round.ID,
		Role:           conversation.RoleSage,
		SageID:         item.SageID,
		SeatOrder:      &seat,
		Content:        "",
		Status:         conversation.MessageThinking,
		CreatedAt:      now,
	}

	storedRound, storedUser, storedReply, err := uc.repository.CreateRound(ctx, round, userMessage, reply)
	if err != nil {
		return err
	}

	if err := sink.Ack(storedRound.ID, storedRound.Seq, storedUser.ID); err != nil {
		uc.endEarly(ctx, storedReply.ID, storedRound.ID)
		return nil
	}

	return uc.stream(ctx, storedReply, storedRound, sage, userInput, sink)
}

func (uc *StartRound) stream(
	ctx context.Context,
	reply conversation.Message,
	round conversation.Round,
	sage SageProfile,
	userInput string,
	sink EventSink,
) error {
	upstreamCtx, cancelUpstream := context.WithCancel(ctx)
	defer cancelUpstream()

	stream, err := uc.generator.Generate(upstreamCtx, GenerateRequest{Sage: sage, Input: userInput})
	if err != nil {
		uc.endEarly(ctx, reply.ID, round.ID)
		uc.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
		return nil
	}

	var firstTextAt *time.Time
	for {
		select {
		case <-ctx.Done():
			cancelUpstream()
			uc.endEarly(ctx, reply.ID, round.ID)
			return nil
		case delta, ok := <-stream:
			if !ok {
				return uc.finish(ctx, reply, round, firstTextAt, sink)
			}
			if delta.Err != nil {
				uc.cut(ctx, reply, round, firstTextAt, sink)
				return nil
			}
			if delta.Text == "" {
				continue
			}
			if firstTextAt == nil {
				at := uc.clock.Now()
				if err := uc.repository.MarkMessageSpeaking(ctx, reply.ID, at); err != nil {
					cancelUpstream()
					uc.cut(ctx, reply, round, nil, sink)
					return nil
				}
				firstTextAt = &at
			}
			if err := uc.repository.AppendMessageText(ctx, reply.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.cut(ctx, reply, round, firstTextAt, sink)
				return nil
			}
			if err := sink.Delta(reply.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.endEarly(ctx, reply.ID, round.ID)
				return nil
			}
		}
	}
}

func (uc *StartRound) finish(
	ctx context.Context,
	reply conversation.Message,
	round conversation.Round,
	firstTextAt *time.Time,
	sink EventSink,
) error {
	if firstTextAt == nil {
		uc.cut(ctx, reply, round, nil, sink)
		return nil
	}
	at := uc.clock.Now()
	if err := uc.repository.FinalizeMessage(ctx, reply.ID, conversation.MessageDone); err != nil {
		uc.cut(ctx, reply, round, firstTextAt, sink)
		return nil
	}
	if err := uc.repository.SettleRound(ctx, round.ID, conversation.RoundSettled, 0, at); err != nil {
		uc.cut(ctx, reply, round, firstTextAt, sink)
		return nil
	}
	if err := sink.SeatDone(reply.ID, conversation.MessageDone, firstTextAt); err != nil {
		return nil
	}
	return sink.RoundSettled(round.ID, conversation.RoundSettled, 0)
}

func (uc *StartRound) cut(
	ctx context.Context,
	reply conversation.Message,
	round conversation.Round,
	firstTextAt *time.Time,
	sink EventSink,
) {
	uc.endEarly(ctx, reply.ID, round.ID)
	if err := sink.SeatDone(reply.ID, conversation.MessageCut, firstTextAt); err != nil {
		return
	}
	uc.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
}

func (uc *StartRound) fail(sink EventSink, code, message string) {
	_ = sink.Failure(code, message)
}

// endEarly 在请求上下文已取消时也能完成定稿，因此换一个不受取消影响的上下文。
func (uc *StartRound) endEarly(ctx context.Context, messageID, roundID string) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	now := uc.clock.Now()
	_ = uc.repository.FinalizeMessage(writeCtx, messageID, conversation.MessageCut)
	_ = uc.repository.PauseRound(writeCtx, roundID, now)
}
