package conversation

import (
	"context"
	"net/netip"
	"strings"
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

// seat 是本轮已定下的一席。
type seat struct {
	number int
	sage   SageProfile
}

// StartRound 校验并驱动一轮应答：私聊一位，群聊按座位顺序逐位。
type StartRound struct {
	repository Repository
	sages      SageDirectory
	profiles   ProfileGate
	billing    Billing
	generator  Generator
	matcher    SeatMatcher
	clock      Clock
	quota      RoundQuota
}

// NewStartRound 装配开轮用例。profiles 是账号的资料门槛，billing 管余额与按条计费，
// matcher 挑群聊阵容，quota 是游客的次数闸门。
func NewStartRound(
	repository Repository,
	sages SageDirectory,
	profiles ProfileGate,
	billing Billing,
	generator Generator,
	matcher SeatMatcher,
	clock Clock,
	quota RoundQuota,
) *StartRound {
	return &StartRound{
		repository: repository, sages: sages, profiles: profiles, billing: billing,
		generator: generator, matcher: matcher, clock: clock, quota: quota,
	}
}

// Execute 定下阵容、落库本轮与全部应答占位，再按座位顺序逐位生成；流开始后的失败以事件收尾。
func (uc *StartRound) Execute(ctx context.Context, input StartRoundInput, sink EventSink) error {
	if !supportedTrigger(input.Trigger) {
		return ErrUnsupportedTrigger
	}
	if input.RequestID == "" {
		return ErrInvalidInput
	}
	userInput := conversation.NormalizeInput(input.Input)
	if userInput == "" {
		return ErrInvalidInput
	}

	current, found, err := uc.repository.GetConversation(ctx, input.ConversationID)
	if err != nil {
		return err
	}
	if !found || !current.BelongsTo(input.Owner) {
		return ErrConversationNotFound
	}
	if current.Kind != conversation.KindSingle && current.Kind != conversation.KindGroup {
		return ErrUnsupportedKind
	}
	// 追问与点名只属于群聊：私聊固定一位，没有阵容可沿用。
	if current.Kind == conversation.KindSingle && input.Trigger != conversation.TriggerQuestion {
		return ErrUnsupportedTrigger
	}
	if (input.Trigger == conversation.TriggerMention) != (input.MentionSageID != nil) {
		return ErrInvalidInput
	}

	if input.Owner.Type == conversation.OwnerAccount {
		completed, err := uc.profiles.ProfileCompleted(ctx, input.Owner.Key)
		if err != nil {
			return err
		}
		if !completed {
			return ErrProfileIncomplete
		}
		// 开轮前先看余额够不够一条；不够就不建轮，客户端改走补额。
		affordable, err := uc.billing.CanAfford(ctx, input.Owner.Key)
		if err != nil {
			return err
		}
		if !affordable {
			return ErrQuotaInsufficient
		}
	}

	if _, exists, err := uc.repository.FindRoundByRequestID(ctx, current.ID, input.RequestID); err != nil {
		return err
	} else if exists {
		return ErrRoundInProgress
	}
	if generating, err := uc.repository.HasGeneratingRound(ctx, current.ID); err != nil {
		return err
	} else if generating {
		return ErrRoundInProgress
	}
	seats, err := uc.resolveSeats(ctx, current, userInput, input.Trigger)
	if err != nil {
		return err
	}
	// 阵容标识先留一份：点名只让被点者应答，但落库的阵容仍是完整当轮阵容。
	rosterIDs := make([]int, len(seats))
	for index := range seats {
		rosterIDs[index] = seats[index].sage.ID
	}
	var roundContext *RoundContext
	if input.Trigger != conversation.TriggerQuestion {
		roundContext = uc.roundContext(ctx, current.ID, userInput, input.Trigger, seats)
	}
	if input.Trigger == conversation.TriggerMention {
		seats, err = mentionSeats(seats, *input.MentionSageID)
		if err != nil {
			return err
		}
	}

	if err := uc.quota.Consume(ctx, current, input.GuestIP); err != nil {
		return err
	}

	now := uc.clock.Now()
	round := conversation.Round{
		ID:             NewID(),
		ConversationID: current.ID,
		RequestID:      input.RequestID,
		Trigger:        input.Trigger,
		MentionSageID:  input.MentionSageID,
		UserInput:      userInput,
		Status:         conversation.RoundGenerating,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	userMessage := conversation.Message{
		ID:             NewID(),
		ConversationID: current.ID,
		RoundID:        round.ID,
		Role:           conversation.RoleUser,
		Content:        userInput,
		Status:         conversation.MessageDone,
		CreatedAt:      now,
	}
	replies := make([]conversation.Message, len(seats))
	for index, item := range seats {
		number := item.number
		sageID := item.sage.ID
		replies[index] = conversation.Message{
			ID:             NewID(),
			ConversationID: current.ID,
			RoundID:        round.ID,
			Role:           conversation.RoleSage,
			SageID:         &sageID,
			SeatOrder:      &number,
			Content:        "",
			Status:         conversation.MessageThinking,
			CreatedAt:      now,
		}
	}

	var (
		storedRound   conversation.Round
		storedUser    conversation.Message
		storedReplies []conversation.Message
	)
	if current.Kind == conversation.KindGroup {
		storedRound, storedUser, storedReplies, err = uc.repository.CreateGroupRound(ctx, round, userMessage, replies, rosterIDs)
	} else {
		var storedReply conversation.Message
		storedRound, storedUser, storedReply, err = uc.repository.CreateRound(ctx, round, userMessage, replies[0])
		storedReplies = []conversation.Message{storedReply}
	}
	if err != nil {
		return err
	}

	if err := sink.Ack(storedRound.ID, storedRound.Seq, storedUser.ID); err != nil {
		uc.abort(ctx, storedReplies, storedRound.ID)
		return nil
	}
	// 阵容只在开新一场时下发；追问与点名沿用当轮阵容，客户端已经知道。
	if current.Kind == conversation.KindGroup && input.Trigger == conversation.TriggerQuestion {
		assignments := make([]SeatAssignment, len(seats))
		for index, item := range seats {
			assignments[index] = SeatAssignment{Seat: item.number, SageID: item.sage.ID}
		}
		if err := sink.Seats(assignments); err != nil {
			uc.abort(ctx, storedReplies, storedRound.ID)
			return nil
		}
	}
	return uc.streamSeats(
		ctx, storedRound, storedReplies, seats, userInput, roundContext,
		current.Kind == conversation.KindGroup, newBillingState(input.Owner, storedRound.ID), sink,
	)
}

// supportedTrigger 判断触发方式是否已开放：开新一场、追问与点名。
func supportedTrigger(trigger conversation.Trigger) bool {
	switch trigger {
	case conversation.TriggerQuestion, conversation.TriggerFollowup, conversation.TriggerMention:
		return true
	default:
		return false
	}
}

// resolveSeats 返回本轮阵容：私聊固定一位；群聊已有阵容就沿用，否则按话题一次选出。
// 追问与点名只沿用已有阵容，没有阵容时按畸形请求拒绝，不重新选人。
func (uc *StartRound) resolveSeats(
	ctx context.Context,
	item conversation.Conversation,
	topic string,
	trigger conversation.Trigger,
) ([]seat, error) {
	switch item.Kind {
	case conversation.KindSingle:
		if item.SageID == nil {
			return nil, ErrUnsupportedKind
		}
		sage, err := uc.sages.OnlineSage(ctx, *item.SageID)
		if err != nil {
			return nil, err
		}
		return []seat{{number: 1, sage: sage}}, nil
	case conversation.KindGroup:
		return uc.groupSeats(ctx, item, topic, trigger)
	default:
		return nil, ErrUnsupportedKind
	}
}

func (uc *StartRound) groupSeats(
	ctx context.Context,
	item conversation.Conversation,
	topic string,
	trigger conversation.Trigger,
) ([]seat, error) {
	if len(item.Seats) >= conversation.MinSeats {
		return uc.seatsByID(ctx, item.Seats)
	}
	if trigger != conversation.TriggerQuestion {
		return nil, ErrInvalidInput
	}

	candidates, err := uc.sages.OnlineSages(ctx)
	if err != nil {
		return nil, err
	}
	chosen, err := uc.matcher.MatchSeats(ctx, MatchRequest{Topic: topic, Candidates: candidates})
	if err != nil {
		return nil, err
	}

	byID := make(map[int]SageProfile, len(candidates))
	for _, profile := range candidates {
		byID[profile.ID] = profile
	}
	seats := make([]seat, 0, conversation.MaxSeats)
	seen := make(map[int]bool, len(chosen))
	for _, id := range chosen {
		profile, ok := byID[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		seats = append(seats, seat{number: len(seats) + 1, sage: profile})
		if len(seats) == conversation.MaxSeats {
			break
		}
	}
	if len(seats) < conversation.MinSeats {
		return nil, ErrMatchEmpty
	}
	return seats, nil
}

// seatsByID 按给定标识与顺序落座，座位号从 1 递增。
func (uc *StartRound) seatsByID(ctx context.Context, ids []int) ([]seat, error) {
	seats := make([]seat, 0, len(ids))
	for index, id := range ids {
		sage, err := uc.sages.OnlineSage(ctx, id)
		if err != nil {
			return nil, err
		}
		seats = append(seats, seat{number: index + 1, sage: sage})
	}
	return seats, nil
}

// mentionSeats 把阵容收窄到被点的一位，座位号保持当轮阵容里的位置。
func mentionSeats(seats []seat, sageID int) ([]seat, error) {
	for _, item := range seats {
		if item.sage.ID == sageID {
			return []seat{item}, nil
		}
	}
	return nil, ErrMentionNotInSeats
}

// roundContext 组装追问与点名的上一轮上下文：上一轮的话题与当轮阵容。
func (uc *StartRound) roundContext(
	ctx context.Context,
	conversationID, topic string,
	trigger conversation.Trigger,
	seats []seat,
) *RoundContext {
	names := make([]string, 0, len(seats))
	for _, item := range seats {
		names = append(names, item.sage.Name)
	}
	item := &RoundContext{Trigger: trigger, Topic: topic, Seats: names}
	previous, found, err := uc.repository.LatestRound(ctx, conversationID)
	if err != nil || !found || previous.UserInput == "" {
		return item
	}
	item.Topic = previous.UserInput
	return item
}

// billingState 记录本轮按条计费的进度；游客没有这一份。
type billingState struct {
	accountRef string
	roundID    string
	charged    int
}

// newBillingState 只为账号建一份计费进度，游客不计费。
func newBillingState(owner conversation.Owner, roundID string) *billingState {
	if owner.Type != conversation.OwnerAccount {
		return nil
	}
	return &billingState{accountRef: owner.Key, roundID: roundID}
}

// settleBalance 下发轮末余额；游客或读不出来时留空，客户端按未知处理。
func (uc *StartRound) settleBalance(ctx context.Context, billing *billingState) *int64 {
	if billing == nil {
		return nil
	}
	balance, err := uc.billing.Balance(ctx, billing.accountRef)
	if err != nil {
		return nil
	}
	return &balance
}

// streamSeats 按座位顺序逐位生成；任何一位没走完就停在本轮暂停或直接结清。
func (uc *StartRound) streamSeats(
	ctx context.Context,
	round conversation.Round,
	replies []conversation.Message,
	seats []seat,
	userInput string,
	roundContext *RoundContext,
	announce bool,
	billing *billingState,
	sink EventSink,
) error {
	// 前面各席说完就把正文攒进来，后一席接着讲。
	earlier := make([]SeatSpeech, 0, len(seats))
	for index, item := range seats {
		reply := replies[index]
		if announce {
			if err := sink.SeatStart(reply.ID, item.number, item.sage.ID); err != nil {
				uc.abort(ctx, replies[index:], round.ID)
				return nil
			}
		}
		written, ok := uc.streamSeat(
			ctx, reply, replies[index+1:], item.sage, userInput, earlier, roundContext, billing, sink,
		)
		if !ok {
			return nil
		}
		earlier = append(earlier, SeatSpeech{Seat: item.number, SageName: item.sage.Name, Text: written})
	}

	charged := 0
	if billing != nil {
		charged = billing.charged
	}
	at := uc.clock.Now()
	if err := uc.repository.SettleRound(ctx, round.ID, conversation.RoundSettled, charged, at); err != nil {
		uc.pause(ctx, round.ID)
		uc.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
		return nil
	}
	return sink.RoundSettled(round.ID, conversation.RoundSettled, charged, uc.settleBalance(ctx, billing))
}

// streamSeat 生成一位的正文；返回这一位已落定的正文，ok 为 false 表示本轮停在这里。
func (uc *StartRound) streamSeat(
	ctx context.Context,
	reply conversation.Message,
	remaining []conversation.Message,
	sage SageProfile,
	userInput string,
	earlier []SeatSpeech,
	roundContext *RoundContext,
	billing *billingState,
	sink EventSink,
) (string, bool) {
	upstreamCtx, cancelUpstream := context.WithCancel(ctx)
	defer cancelUpstream()

	stream, err := uc.generator.Generate(
		upstreamCtx,
		GenerateRequest{Sage: sage, Input: userInput, Earlier: earlier, Context: roundContext},
	)
	if err != nil {
		uc.cutSeat(ctx, reply, nil, sink, true)
		return "", false
	}

	var written strings.Builder
	var firstTextAt *time.Time
	for {
		select {
		case <-ctx.Done():
			cancelUpstream()
			uc.abort(ctx, []conversation.Message{reply}, reply.RoundID)
			return "", false
		case delta, ok := <-stream:
			if !ok {
				if !uc.finishSeat(ctx, reply, firstTextAt, sink) {
					return "", false
				}
				return written.String(), true
			}
			if delta.Err != nil {
				uc.cutSeat(ctx, reply, firstTextAt, sink, true)
				return "", false
			}
			if delta.Text == "" {
				continue
			}
			if firstTextAt == nil {
				at := uc.clock.Now()
				// 首个字到达就计一条；余额不足时不收这段字，该位定稿中断、余下座位不再生成。
				if billing != nil {
					charged, err := uc.billing.ChargeAnswer(ctx, billing.accountRef, billing.roundID, reply.ID, at)
					if err != nil {
						cancelUpstream()
						uc.cutSeat(ctx, reply, nil, sink, true)
						return "", false
					}
					if !charged {
						cancelUpstream()
						uc.haltSeat(ctx, billing, reply, remaining, sink)
						return "", false
					}
					billing.charged++
				}
				if err := uc.repository.MarkMessageSpeaking(ctx, reply.ID, at); err != nil {
					cancelUpstream()
					uc.cutSeat(ctx, reply, nil, sink, true)
					return "", false
				}
				firstTextAt = &at
			}
			if err := uc.repository.AppendMessageText(ctx, reply.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.cutSeat(ctx, reply, firstTextAt, sink, true)
				return "", false
			}
			written.WriteString(delta.Text)
			if err := sink.Delta(reply.ID, delta.Text); err != nil {
				cancelUpstream()
				uc.abort(ctx, []conversation.Message{reply}, reply.RoundID)
				return "", false
			}
		}
	}
}

func (uc *StartRound) finishSeat(
	ctx context.Context,
	reply conversation.Message,
	firstTextAt *time.Time,
	sink EventSink,
) bool {
	if firstTextAt == nil {
		uc.cutSeat(ctx, reply, nil, sink, true)
		return false
	}
	if err := uc.repository.FinalizeMessage(ctx, reply.ID, conversation.MessageDone); err != nil {
		uc.cutSeat(ctx, reply, firstTextAt, sink, true)
		return false
	}
	if err := sink.SeatDone(reply.ID, conversation.MessageDone, firstTextAt); err != nil {
		uc.pause(ctx, reply.RoundID)
		return false
	}
	return true
}

// haltSeat 在首字时余额不足：该位定稿中断、余下座位不再生成，本轮直接结清为 halted。
func (uc *StartRound) haltSeat(
	ctx context.Context,
	billing *billingState,
	stopped conversation.Message,
	remaining []conversation.Message,
	sink EventSink,
) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = uc.repository.FinalizeMessage(writeCtx, stopped.ID, conversation.MessageCut)
	for _, reply := range remaining {
		_ = uc.repository.FinalizeMessage(writeCtx, reply.ID, conversation.MessageCut)
	}
	at := uc.clock.Now()
	_ = uc.repository.SettleRound(writeCtx, stopped.RoundID, conversation.RoundHalted, billing.charged, at)
	if err := sink.SeatDone(stopped.ID, conversation.MessageCut, nil); err != nil {
		return
	}
	_ = sink.RoundSettled(
		stopped.RoundID, conversation.RoundHalted, billing.charged, uc.settleBalance(writeCtx, billing),
	)
}

func (uc *StartRound) cutSeat(
	ctx context.Context,
	reply conversation.Message,
	firstTextAt *time.Time,
	sink EventSink,
	notify bool,
) bool {
	uc.abort(ctx, []conversation.Message{reply}, reply.RoundID)
	if err := sink.SeatDone(reply.ID, conversation.MessageCut, firstTextAt); err != nil {
		return false
	}
	if notify {
		uc.fail(sink, "UPSTREAM_FAILED", "这一轮没接住，已写的内容都留着。")
	}
	return false
}

func (uc *StartRound) fail(sink EventSink, code, message string) {
	_ = sink.Failure(code, message)
}

// abort 在客户端已断开或事件发不出去时，把本轮占位定稿为中断并暂停。
func (uc *StartRound) abort(ctx context.Context, replies []conversation.Message, roundID string) {
	uc.endEarly(ctx, replies)
	if roundID != "" {
		uc.pause(ctx, roundID)
	}
}

// pause 把一轮停在暂停态，等待后续议题接续。
func (uc *StartRound) pause(ctx context.Context, roundID string) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = uc.repository.PauseRound(writeCtx, roundID, uc.clock.Now())
}

// endEarly 在请求上下文已取消时也能完成定稿，因此换一个不受取消影响的上下文。
func (uc *StartRound) endEarly(ctx context.Context, replies []conversation.Message) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	for _, reply := range replies {
		_ = uc.repository.FinalizeMessage(writeCtx, reply.ID, conversation.MessageCut)
	}
}
