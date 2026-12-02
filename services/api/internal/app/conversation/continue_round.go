package conversation

import (
	"context"
	"sort"
	"strings"
	"time"

	"lunyu/internal/domain/conversation"
)

// ContinueAction 是暂停轮上使用者可选的出口。
type ContinueAction string

const (
	// ContinueRetry 从已保存正文之后续写该位，完成后接着跑完余下座位。
	ContinueRetry ContinueAction = "retry"
	// ContinueNext 把该位保持中断，从下一座位接着跑完余下座位。
	ContinueNext ContinueAction = "next"
)

// ContinueRoundInput 是一次续写请求。
type ContinueRoundInput struct {
	Owner     conversation.Owner
	RoundID   string
	Action    ContinueAction
	MessageID string
}

// ContinueRound 处理暂停轮上的重试与让下一位接着。
type ContinueRound struct {
	repository Repository
	sages      SageDirectory
	billing    Billing
	generator  Generator
	clock      Clock
	config     StreamConfig
	runner     *seatStream
}

// NewContinueRound 装配续写用例。billing 只用来在结清时下发余额，续写部分不再计费。
func NewContinueRound(
	repository Repository,
	sages SageDirectory,
	billing Billing,
	generator Generator,
	clock Clock,
	config StreamConfig,
) *ContinueRound {
	return &ContinueRound{
		repository: repository, sages: sages, billing: billing, generator: generator, clock: clock,
		config: config,
		runner: newSeatStream(repository, billing, generator, clock, config),
	}
}

// Execute 校验暂停轮与该位应答，续写或接续；失败以事件收尾。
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

	switch item.Kind {
	case conversation.KindSingle:
		return uc.executeSingle(ctx, item, round, input, sink)
	case conversation.KindGroup:
		return uc.executeGroup(ctx, item, round, input, sink)
	default:
		return ErrUnsupportedKind
	}
}

// executeSingle 保持单聊的「重试」与「就这样吧」：只续写同一条，完成后结清。
func (uc *ContinueRound) executeSingle(
	ctx context.Context,
	item conversation.Conversation,
	round conversation.Round,
	input ContinueRoundInput,
	sink EventSink,
) error {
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

// executeGroup 在暂停轮上续写或跳过中断的一位，再按座位顺序跑完余下座位。
func (uc *ContinueRound) executeGroup(
	ctx context.Context,
	item conversation.Conversation,
	round conversation.Round,
	input ContinueRoundInput,
	sink EventSink,
) error {
	messages, err := uc.repository.ListRoundMessages(ctx, round.ID)
	if err != nil {
		return err
	}
	cut, err := uc.groupTargetMessage(ctx, round, messages, input)
	if err != nil {
		return err
	}
	if cut.SageID == nil {
		return ErrUnsupportedKind
	}
	seatNumber := 1
	if cut.SeatOrder != nil {
		seatNumber = *cut.SeatOrder
	}

	earlier, err := uc.earlierSpeeches(ctx, messages, seatNumber)
	if err != nil {
		return err
	}
	replies, seats, err := uc.remainingSeats(ctx, messages, seatNumber)
	if err != nil {
		return err
	}

	cutSage, err := uc.sages.OnlineSage(ctx, *cut.SageID)
	if err != nil {
		return err
	}
	billing := resumeBillingState(input.Owner, round.ID, round.ChargedCount)
	at := uc.clock.Now()
	if input.Action == ContinueRetry {
		if err := uc.repository.ResumeRound(ctx, round.ID, cut.ID, at); err != nil {
			return err
		}
		if err := sink.SeatStart(cut.ID, seatNumber, *cut.SageID); err != nil {
			uc.cutGroup(ctx, cut, cut.FirstTextAt, round, billing, sink)
			return nil
		}
		content, ok := uc.continueSeat(ctx, round, cut, cutSage, earlier, replies, billing, sink)
		if !ok {
			return nil
		}
		earlier = append(earlier, SeatSpeech{Seat: seatNumber, SageName: cutSage.Name, Text: content})
	} else {
		if err := uc.repository.ReopenRound(ctx, round.ID, at); err != nil {
			return err
		}
	}

	return uc.runner.run(
		ctx, round, replies, seats, round.UserInput, earlier, nil, true, billing, sink,
	)
}

// groupTargetMessage 找出本次续写针对的中断应答：重试用请求带的那条，接着跑用最前面一条中断。
func (uc *ContinueRound) groupTargetMessage(
	ctx context.Context,
	round conversation.Round,
	messages []conversation.Message,
	input ContinueRoundInput,
) (conversation.Message, error) {
	if input.Action == ContinueRetry {
		if input.MessageID == "" {
			return conversation.Message{}, ErrInvalidInput
		}
		message, found, err := uc.repository.GetMessage(ctx, input.MessageID)
		if err != nil {
			return conversation.Message{}, err
		}
		if !found || message.RoundID != round.ID || message.Role != conversation.RoleSage ||
			message.Status != conversation.MessageCut {
			return conversation.Message{}, ErrMessageNotFound
		}
		return message, nil
	}
	for _, message := range messages {
		if message.Role == conversation.RoleSage && message.Status == conversation.MessageCut {
			return message, nil
		}
	}
	return conversation.Message{}, ErrMessageNotFound
}

// earlierSpeeches 取该位之前已经说完的各席正文，按座位顺序带进生成请求。
func (uc *ContinueRound) earlierSpeeches(
	ctx context.Context,
	messages []conversation.Message,
	seatNumber int,
) ([]SeatSpeech, error) {
	speeches := make([]SeatSpeech, 0, conversation.MaxSeats)
	for _, message := range messages {
		if message.Role != conversation.RoleSage || message.SeatOrder == nil ||
			*message.SeatOrder >= seatNumber || message.Status != conversation.MessageDone ||
			message.Content == "" || message.SageID == nil {
			continue
		}
		sage, err := uc.sages.OnlineSage(ctx, *message.SageID)
		if err != nil {
			return nil, err
		}
		speeches = append(speeches, SeatSpeech{Seat: *message.SeatOrder, SageName: sage.Name, Text: message.Content})
	}
	return speeches, nil
}

// remainingSeats 取该位之后尚未跑完的座位，按座位号排好并补齐智者档案。
func (uc *ContinueRound) remainingSeats(
	ctx context.Context,
	messages []conversation.Message,
	seatNumber int,
) ([]conversation.Message, []seat, error) {
	type remaining struct {
		message conversation.Message
		sage    SageProfile
		seat    int
	}
	items := make([]remaining, 0, conversation.MaxSeats)
	for _, message := range messages {
		if message.Role != conversation.RoleSage || message.SeatOrder == nil ||
			*message.SeatOrder <= seatNumber || message.SageID == nil {
			continue
		}
		if message.Status == conversation.MessageDone {
			continue
		}
		sage, err := uc.sages.OnlineSage(ctx, *message.SageID)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, remaining{message: message, sage: sage, seat: *message.SeatOrder})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].seat < items[j].seat })
	replies := make([]conversation.Message, 0, len(items))
	seats := make([]seat, 0, len(items))
	for _, item := range items {
		replies = append(replies, item.message)
		seats = append(seats, seat{number: item.seat, sage: item.sage})
	}
	return replies, seats, nil
}

// continueSeat 把已保存正文当作前缀续写同一条；续写部分不重复计费。
func (uc *ContinueRound) continueSeat(
	ctx context.Context,
	round conversation.Round,
	message conversation.Message,
	sage SageProfile,
	earlier []SeatSpeech,
	remaining []conversation.Message,
	billing *billingState,
	sink EventSink,
) (string, bool) {
	upstreamCtx, cancelUpstream := context.WithCancel(ctx)
	defer cancelUpstream()

	stopHeartbeat := uc.runner.startHeartbeat(ctx, round.ID)
	defer stopHeartbeat()

	firstTokenTimer, firstTokenC := newTimeout(uc.config.FirstTokenTimeout)
	defer stopTimeout(firstTokenTimer)
	totalTimer, totalC := newTimeout(uc.config.TotalTimeout)
	defer stopTimeout(totalTimer)
	if message.FirstTextAt != nil {
		// 这一位上次已经出过首字，本次续写不再受首字超时约束。
		firstTokenC = nil
		stopTimeout(firstTokenTimer)
	}

	stream, err := uc.generator.Generate(upstreamCtx, GenerateRequest{
		Sage: sage, Input: round.UserInput, Written: message.Content, Earlier: earlier,
		Seat: seatNumberOf(message),
	})
	if err != nil {
		uc.cutGroup(ctx, message, message.FirstTextAt, round, billing, sink)
		return "", false
	}

	var written strings.Builder
	firstTextAt := message.FirstTextAt
	for {
		select {
		case <-ctx.Done():
			cancelUpstream()
			uc.runner.endEarly(ctx, []conversation.Message{message})
			uc.runner.pause(ctx, round.ID, chargedOf(billing))
			return "", false
		case <-firstTokenC:
			firstTokenC = nil
			if firstTextAt != nil {
				continue
			}
			// 首字超时按「首字前失败」处理：该位定稿中断、本轮暂停。
			cancelUpstream()
			uc.cutGroup(ctx, message, nil, round, billing, sink)
			return "", false
		case <-totalC:
			// 整体超时按「连接断开」处理：已写正文保留、本轮暂停。
			cancelUpstream()
			uc.cutGroup(ctx, message, firstTextAt, round, billing, sink)
			return "", false
		case delta, ok := <-stream:
			if !ok {
				if firstTextAt == nil {
					uc.cutGroup(ctx, message, nil, round, billing, sink)
					return "", false
				}
				if err := uc.repository.FinalizeMessage(ctx, message.ID, conversation.MessageDone); err != nil {
					uc.cutGroup(ctx, message, firstTextAt, round, billing, sink)
					return "", false
				}
				if err := sink.SeatDone(message.ID, conversation.MessageDone, firstTextAt); err != nil {
					uc.runner.pause(ctx, round.ID, chargedOf(billing))
					return "", false
				}
				return message.Content + written.String(), true
			}
			if delta.Err != nil {
				uc.cutGroup(ctx, message, firstTextAt, round, billing, sink)
				return "", false
			}
			if delta.Text == "" {
				continue
			}
			if firstTextAt == nil {
				at := uc.clock.Now()
				if billing != nil {
					charged, err := uc.billing.ChargeAnswer(ctx, billing.accountRef, billing.roundID, message.ID, at)
					if err != nil {
						cancelUpstream()
						uc.cutGroup(ctx, message, nil, round, billing, sink)
						return "", false
					}
					if !charged {
						cancelUpstream()
						uc.runner.haltSeat(ctx, billing, message, remaining, sink)
						return "", false
					}
					billing.charged++
				}
				if err := uc.repository.MarkMessageSpeaking(ctx, message.ID, at); err != nil {
					cancelUpstream()
					uc.cutGroup(ctx, message, nil, round, billing, sink)
					return "", false
				}
				firstTextAt = &at
				firstTokenC = nil
				stopTimeout(firstTokenTimer)
			}
			if err := uc.repository.AppendMessageText(ctx, message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.cutGroup(ctx, message, firstTextAt, round, billing, sink)
				return "", false
			}
			written.WriteString(delta.Text)
			if err := sink.Delta(message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.runner.endEarly(ctx, []conversation.Message{message})
				uc.runner.pause(ctx, round.ID, chargedOf(billing))
				return "", false
			}
		}
	}
}

// cutGroup 续写再次断流：该位仍为中断、本轮仍暂停，余下座位不生成。
func (uc *ContinueRound) cutGroup(
	ctx context.Context,
	message conversation.Message,
	firstTextAt *time.Time,
	round conversation.Round,
	billing *billingState,
	sink EventSink,
) {
	uc.runner.endEarly(ctx, []conversation.Message{message})
	uc.runner.pause(ctx, round.ID, chargedOf(billing))
	if err := sink.SeatDone(message.ID, conversation.MessageCut, firstTextAt); err != nil {
		return
	}
	// 这一位没说完就是本轮暂停：在 seat_done(cut) 之后补一帧 round_paused，流在此结束。
	if err := sink.RoundPaused(message.RoundID, message.ID); err != nil {
		return
	}
	uc.runner.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
}

// stream 是单聊的续写：只重试一条，完成后直接结清。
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

	stopHeartbeat := uc.runner.startHeartbeat(ctx, round.ID)
	defer stopHeartbeat()

	firstTokenTimer, firstTokenC := newTimeout(uc.config.FirstTokenTimeout)
	defer stopTimeout(firstTokenTimer)
	totalTimer, totalC := newTimeout(uc.config.TotalTimeout)
	defer stopTimeout(totalTimer)
	if message.FirstTextAt != nil {
		firstTokenC = nil
		stopTimeout(firstTokenTimer)
	}

	stream, err := uc.generator.Generate(upstreamCtx, GenerateRequest{
		Sage: sage, Input: round.UserInput, Written: message.Content,
		Seat: seatNumberOf(message),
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
			uc.endEarly(ctx, message.ID, round.ID, round.ChargedCount)
			return nil
		case <-firstTokenC:
			firstTokenC = nil
			if message.FirstTextAt != nil {
				continue
			}
			cancelUpstream()
			uc.cut(ctx, message, round, sink)
			return nil
		case <-totalC:
			cancelUpstream()
			uc.cut(ctx, message, round, sink)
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
			if message.FirstTextAt == nil {
				// 首字已到，后续不再受首字超时约束。
				firstTokenC = nil
				stopTimeout(firstTokenTimer)
			}
			if err := uc.repository.AppendMessageText(ctx, message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.cut(ctx, message, round, sink)
				return nil
			}
			if err := sink.Delta(message.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.endEarly(ctx, message.ID, round.ID, round.ChargedCount)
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
	uc.endEarly(ctx, message.ID, round.ID, round.ChargedCount)
	if err := sink.SeatDone(message.ID, conversation.MessageCut, message.FirstTextAt); err != nil {
		return
	}
	// 这一位没说完就是本轮暂停：在 seat_done(cut) 之后补一帧 round_paused，流在此结束。
	if err := sink.RoundPaused(message.RoundID, message.ID); err != nil {
		return
	}
	uc.fail(sink)
}

// balanceOf 读账号当前余额；游客留空。读失败时留空但记一条 warn，带账号标识，不静默吞掉。
func (uc *ContinueRound) balanceOf(ctx context.Context, item conversation.Conversation) *int64 {
	if item.OwnerType != conversation.OwnerAccount {
		return nil
	}
	balance, err := uc.billing.Balance(ctx, item.OwnerKey)
	if err != nil {
		if uc.config.Logger != nil {
			uc.config.Logger.WarnContext(ctx, "read balance at round end failed",
				"account_ref", item.OwnerKey, "error", err,
			)
		}
		return nil
	}
	return &balance
}

func (uc *ContinueRound) fail(sink EventSink) {
	_ = sink.Failure("UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
}

// endEarly 在请求上下文已取消时也能完成定稿，因此换一个不受取消影响的上下文。
func (uc *ContinueRound) endEarly(ctx context.Context, messageID, roundID string, charged int) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	now := uc.clock.Now()
	_ = uc.repository.FinalizeMessage(writeCtx, messageID, conversation.MessageCut)
	_ = uc.repository.PauseRound(writeCtx, roundID, charged, now)
}
