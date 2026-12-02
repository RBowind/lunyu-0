package conversation

import (
	"context"
	"net/netip"
	"time"

	"lunyu/internal/domain/conversation"
)

// StaleRoundAfter 是残留判定窗口：生成中超过这段时间没有刷新 updated_at 的轮按残留回收。
const StaleRoundAfter = 120 * time.Second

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
	config     StreamConfig
	stream     *seatStream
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
	config StreamConfig,
) *StartRound {
	return &StartRound{
		repository: repository, sages: sages, profiles: profiles, billing: billing,
		generator: generator, matcher: matcher, clock: clock, quota: quota, config: config,
		stream: newSeatStream(repository, billing, generator, clock, config),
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
	now := uc.clock.Now()
	// 开轮前先回收本会话的残留轮：超时的生成中轮与暂停轮都提前终止，已写正文保留。
	// 不另起后台清扫任务，回收与开轮在同一条请求路径上。
	if err := uc.repository.ReclaimStaleRounds(ctx, current.ID, now.Add(-StaleRoundAfter), now); err != nil {
		return err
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

	// 游客次数只换凭据，判定与扣减随建轮写在同一事务里，建轮失败时不会白扣。
	var claim *GuestQuotaClaim
	if current.OwnerType == conversation.OwnerGuest {
		claim, err = uc.quota.Claim(ctx, current, input.GuestIP)
		if err != nil {
			return err
		}
	}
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
		storedRound, storedUser, storedReplies, err = uc.repository.CreateGroupRound(
			ctx, round, userMessage, replies, rosterIDs, claim,
		)
	} else {
		var storedReply conversation.Message
		storedRound, storedUser, storedReply, err = uc.repository.CreateRound(
			ctx, round, userMessage, replies[0], claim,
		)
		storedReplies = []conversation.Message{storedReply}
	}
	if err != nil {
		return err
	}

	if err := sink.Ack(storedRound.ID, storedRound.Seq, storedUser.ID); err != nil {
		uc.stream.abort(ctx, storedReplies, storedRound.ID, 0)
		return nil
	}
	// 阵容只在开新一场时下发；追问与点名沿用当轮阵容，客户端已经知道。
	if current.Kind == conversation.KindGroup && input.Trigger == conversation.TriggerQuestion {
		assignments := make([]SeatAssignment, len(seats))
		for index, item := range seats {
			assignments[index] = SeatAssignment{Seat: item.number, SageID: item.sage.ID}
		}
		if err := sink.Seats(assignments); err != nil {
			uc.stream.abort(ctx, storedReplies, storedRound.ID, 0)
			return nil
		}
	}
	return uc.stream.run(
		ctx, storedRound, storedReplies, seats, userInput, nil, roundContext,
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
