package conversation

import (
	"context"
	"time"

	"lunyu/internal/domain/conversation"
)

// ContinueAction 是暂停轮上使用者可选的出口。
type ContinueAction string

const (
	// ContinueRetry 从已保存正文之后续写该位，完成后结清本轮。
	ContinueRetry ContinueAction = "retry"
	// ContinueNext 把该位保持中断，直接结清本轮。
	ContinueNext ContinueAction = "next"
)

// ContinueRoundInput 是一次续写请求。
type ContinueRoundInput struct {
	Owner     conversation.Owner
	RoundID   string
	Action    ContinueAction
	MessageID string
}

// ContinueRound 处理暂停轮上的重试与就这样吧。
type ContinueRound struct {
	repository Repository
	sages      SageDirectory
	billing    Billing
	generator  Generator
	clock      Clock
}

// NewContinueRound 装配续写用例。billing 只用来在结清时下发余额，续写不再计费。
func NewContinueRound(
	repository Repository,
	sages SageDirectory,
	billing Billing,
	generator Generator,
	clock Clock,
) *ContinueRound {
	return &ContinueRound{repository: repository, sages: sages, billing: billing, generator: generator, clock: clock}
}

// Execute 校验暂停轮与该位应答，续写或结清；失败以事件收尾。
func (uc *ContinueRound) Execute(ctx context.Context, input ContinueRoundInput, sink EventSink) error {
	if input.Action != ContinueRetry && input.Action != ContinueNext {
		return ErrInvalidInput
	}
	if input.RoundID == "" {
		return ErrInvalidInput
	}

	round, found, err := uc.repository.GetRound(ctx, input.RoundID)
	if err != nil {
		return err
	}
	if !found || round.Status != conversation.RoundPaused {
		return ErrRoundNotPaused
	}

	item, found, err := uc.repository.GetConversation(ctx, round.ConversationID)
	if err != nil {
		return err
	}
	if !found || !item.BelongsTo(input.Owner) {
		return ErrConversationNotFound
	}
	if item.Kind != conversation.KindSingle {
		return ErrUnsupportedKind
	}

	if input.Action == ContinueNext {
		at := uc.clock.Now()
		if err := uc.repository.SettleRound(ctx, round.ID, conversation.RoundSettled, round.ChargedCount, at); err != nil {
			return err
		}
		return sink.RoundSettled(round.ID, conversation.RoundSettled, round.ChargedCount, uc.balanceOf(ctx, item))
	}

	if input.MessageID == "" {
		return ErrInvalidInput
	}
	message, found, err := uc.repository.GetMessage(ctx, input.MessageID)
	if err != nil {
		return err
	}
	if !found || message.RoundID != round.ID || message.Role != conversation.RoleSage ||
		message.Status != conversation.MessageCut {
		return ErrMessageNotFound
	}

	sageID := item.SageID
	if message.SageID != nil {
		sageID = message.SageID
	}
	if sageID == nil {
		return ErrUnsupportedKind
	}
	sage, err := uc.sages.OnlineSage(ctx, *sageID)
	if err != nil {
		return err
	}

	at := uc.clock.Now()
	if err := uc.repository.ResumeRound(ctx, round.ID, message.ID, at); err != nil {
		return err
	}
	seat := 1
	if message.SeatOrder != nil {
		seat = *message.SeatOrder
	}
	if err := sink.SeatStart(message.ID, seat, *sageID); err != nil {
		uc.cut(ctx, message, round, sink)
		return nil
	}
	return uc.stream(ctx, item, message, round, sage, sink)
}

func (uc *ContinueRound) stream(
	ctx context.Context,
	item conversation.Conversation,
	message conversation.Message,
	round conversation.Round,
	sage SageProfile,
	sink EventSink,
) error {
	upstreamCtx, cancelUpstream := context.WithCancel(ctx)
	defer cancelUpstream()

	stream, err := uc.generator.Generate(upstreamCtx, GenerateRequest{
		Sage: sage, Input: round.UserInput, Written: message.Content,
	})
	if err != nil {
		uc.cut(ctx, message, round, sink)
		uc.fail(sink)
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			cancelUpstream()
			uc.endEarly(ctx, message.ID, round.ID)
			return nil
		case delta, ok := <-stream:
			if !ok {
				return uc.finish(ctx, item, message, round, sink)
			}
			if delta.Err != nil {
				uc.cut(ctx, message, round, sink)
				return nil
			}
			if delta.Text == "" {
				continue
			}
			if err := uc.repository.AppendMessageText(ctx, message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.cut(ctx, message, round, sink)
				return nil
			}
			if err := sink.Delta(message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.endEarly(ctx, message.ID, round.ID)
				return nil
			}
		}
	}
}

func (uc *ContinueRound) finish(
	ctx context.Context,
	item conversation.Conversation,
	message conversation.Message,
	round conversation.Round,
	sink EventSink,
) error {
	at := uc.clock.Now()
	if err := uc.repository.FinalizeMessage(ctx, message.ID, conversation.MessageDone); err != nil {
		uc.cut(ctx, message, round, sink)
		return nil
	}
	if err := uc.repository.SettleRound(ctx, round.ID, conversation.RoundSettled, round.ChargedCount, at); err != nil {
		uc.cut(ctx, message, round, sink)
		return nil
	}
	if err := sink.SeatDone(message.ID, conversation.MessageDone, message.FirstTextAt); err != nil {
		return nil
	}
	return sink.RoundSettled(round.ID, conversation.RoundSettled, round.ChargedCount, uc.balanceOf(ctx, item))
}

func (uc *ContinueRound) cut(
	ctx context.Context,
	message conversation.Message,
	round conversation.Round,
	sink EventSink,
) {
	uc.endEarly(ctx, message.ID, round.ID)
	if err := sink.SeatDone(message.ID, conversation.MessageCut, message.FirstTextAt); err != nil {
		return
	}
	uc.fail(sink)
}

// balanceOf 读账号当前余额；游客或读不出来时留空，客户端按未知处理。
func (uc *ContinueRound) balanceOf(ctx context.Context, item conversation.Conversation) *int64 {
	if item.OwnerType != conversation.OwnerAccount {
		return nil
	}
	balance, err := uc.billing.Balance(ctx, item.OwnerKey)
	if err != nil {
		return nil
	}
	return &balance
}

func (uc *ContinueRound) fail(sink EventSink) {
	_ = sink.Failure("UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
}

// endEarly 在请求上下文已取消时也能完成定稿，因此换一个不受取消影响的上下文。
func (uc *ContinueRound) endEarly(ctx context.Context, messageID, roundID string) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	now := uc.clock.Now()
	_ = uc.repository.FinalizeMessage(writeCtx, messageID, conversation.MessageCut)
	_ = uc.repository.PauseRound(writeCtx, roundID, now)
}
