package conversation_test

import (
	"context"
	"net/netip"
	"sort"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

func TestConversationApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "会话用例")
}

type fakeRepository struct {
	conversation      conversation.Conversation
	conversationFound bool
	latest            conversation.Conversation
	latestFound       bool
	listMessages      []conversation.Message
	listCalls         []listCall
	rounds            map[string]conversation.Round
	roundStates       map[string]conversation.Round
	resumed           []resumeCall
	generating        bool
	createRoundCalls  int
	createRoundErr    error
	createdRounds     []conversation.Round
	createdUsers      []conversation.Message
	createdReplies    []conversation.Message
	storedMessages    map[string]conversation.Message
	createdConvs      []conversation.Conversation
	finalized         map[string]conversation.MessageStatus
	settled           *settledCall
	paused            []string
	pausedCharged     []int
	reopened          []string
	halted            []string
	reclaims          []reclaimCall
	touchMu           sync.Mutex
	touches           []string
	guestClaims       []*app.GuestQuotaClaim
	speaking          map[string]time.Time
	groupRoundCalls   int
	createdGroupSeats [][]int
	groupReplies      [][]conversation.Message
	latestRound       conversation.Round
	latestRoundFound  bool
	latestRoundCalls  []string
}

type listCall struct {
	before *int
	limit  int
}

type reclaimCall struct {
	conversationID string
	staleBefore    time.Time
	at             time.Time
}

type settledCall struct {
	roundID      string
	status       conversation.RoundStatus
	chargedCount int
}

type resumeCall struct {
	roundID   string
	messageID string
	at        time.Time
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		rounds:         map[string]conversation.Round{},
		roundStates:    map[string]conversation.Round{},
		storedMessages: map[string]conversation.Message{},
		finalized:      map[string]conversation.MessageStatus{},
		speaking:       map[string]time.Time{},
	}
}

func (f *fakeRepository) FindLatestSingle(_ context.Context, _ conversation.Owner, _ int) (conversation.Conversation, bool, error) {
	return f.latest, f.latestFound, nil
}

func (f *fakeRepository) CreateConversation(_ context.Context, item conversation.Conversation) error {
	f.createdConvs = append(f.createdConvs, item)
	return nil
}

func (f *fakeRepository) GetConversation(_ context.Context, id string) (conversation.Conversation, bool, error) {
	if f.conversationFound && f.conversation.ID == id {
		return f.conversation, true, nil
	}
	return conversation.Conversation{}, false, nil
}

func (f *fakeRepository) LatestRound(_ context.Context, conversationID string) (conversation.Round, bool, error) {
	f.latestRoundCalls = append(f.latestRoundCalls, conversationID)
	if !f.latestRoundFound {
		return conversation.Round{}, false, nil
	}
	return f.latestRound, true, nil
}

func (f *fakeRepository) FindRoundByRequestID(_ context.Context, conversationID, requestID string) (conversation.Round, bool, error) {
	item, ok := f.rounds[conversationID+"|"+requestID]
	return item, ok, nil
}

func (f *fakeRepository) HasGeneratingRound(_ context.Context, _ string) (bool, error) {
	return f.generating, nil
}

func (f *fakeRepository) CreateRound(_ context.Context, round conversation.Round, user, reply conversation.Message, claim *app.GuestQuotaClaim) (conversation.Round, conversation.Message, conversation.Message, error) {
	f.createRoundCalls++
	f.guestClaims = append(f.guestClaims, claim)
	if f.createRoundErr != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, f.createRoundErr
	}
	round.Seq = 1
	user.Seq = 1
	reply.Seq = 2
	f.createdRounds = append(f.createdRounds, round)
	f.createdUsers = append(f.createdUsers, user)
	f.createdReplies = append(f.createdReplies, reply)
	f.roundStates[round.ID] = round
	f.storedMessages[reply.ID] = reply
	return round, user, reply, nil
}

func (f *fakeRepository) CreateGroupRound(_ context.Context, round conversation.Round, user conversation.Message, replies []conversation.Message, seats []int, claim *app.GuestQuotaClaim) (conversation.Round, conversation.Message, []conversation.Message, error) {
	f.groupRoundCalls++
	f.guestClaims = append(f.guestClaims, claim)
	if f.createRoundErr != nil {
		return conversation.Round{}, conversation.Message{}, nil, f.createRoundErr
	}
	f.createdRounds = append(f.createdRounds, round)
	f.createdUsers = append(f.createdUsers, user)
	f.createdGroupSeats = append(f.createdGroupSeats, seats)

	user.Seq = 1
	for index := range replies {
		replies[index].Seq = user.Seq + 1 + index
		f.createdReplies = append(f.createdReplies, replies[index])
		f.storedMessages[replies[index].ID] = replies[index]
	}
	f.groupReplies = append(f.groupReplies, replies)
	f.conversation.Seats = seats
	return round, user, replies, nil
}

func (f *fakeRepository) MarkMessageSpeaking(_ context.Context, messageID string, at time.Time) error {
	f.speaking[messageID] = at
	item := f.storedMessages[messageID]
	item.Status = conversation.MessageSpeaking
	item.FirstTextAt = &at
	f.storedMessages[messageID] = item
	return nil
}

func (f *fakeRepository) AppendMessageText(_ context.Context, messageID, text string) error {
	item := f.storedMessages[messageID]
	item.Content += text
	f.storedMessages[messageID] = item
	return nil
}

func (f *fakeRepository) FinalizeMessage(_ context.Context, messageID string, status conversation.MessageStatus) error {
	f.finalized[messageID] = status
	item := f.storedMessages[messageID]
	item.Status = status
	f.storedMessages[messageID] = item
	return nil
}

func (f *fakeRepository) SettleRound(_ context.Context, roundID string, status conversation.RoundStatus, chargedCount int, _ time.Time) error {
	f.settled = &settledCall{roundID: roundID, status: status, chargedCount: chargedCount}
	item := f.roundStates[roundID]
	item.Status = status
	item.ChargedCount = chargedCount
	f.roundStates[roundID] = item
	return nil
}

func (f *fakeRepository) PauseRound(_ context.Context, roundID string, chargedCount int, _ time.Time) error {
	f.paused = append(f.paused, roundID)
	f.pausedCharged = append(f.pausedCharged, chargedCount)
	item := f.roundStates[roundID]
	item.Status = conversation.RoundPaused
	item.ChargedCount = chargedCount
	f.roundStates[roundID] = item
	return nil
}

func (f *fakeRepository) ReopenRound(_ context.Context, roundID string, _ time.Time) error {
	f.reopened = append(f.reopened, roundID)
	item := f.roundStates[roundID]
	item.Status = conversation.RoundGenerating
	f.roundStates[roundID] = item
	return nil
}

func (f *fakeRepository) ReclaimStaleRounds(
	_ context.Context, conversationID string, staleBefore, at time.Time,
) error {
	f.reclaims = append(f.reclaims, reclaimCall{conversationID: conversationID, staleBefore: staleBefore, at: at})
	for id, item := range f.roundStates {
		if item.ConversationID != conversationID {
			continue
		}
		stale := item.Status == conversation.RoundGenerating && item.UpdatedAt.Before(staleBefore)
		if item.Status != conversation.RoundPaused && !stale {
			continue
		}
		item.Status = conversation.RoundHalted
		item.SettledAt = &at
		f.roundStates[id] = item
		f.halted = append(f.halted, id)
		if stale {
			f.generating = false
		}
		for messageID, message := range f.storedMessages {
			if message.RoundID == id &&
				(message.Status == conversation.MessageThinking || message.Status == conversation.MessageSpeaking) {
				message.Status = conversation.MessageCut
				f.storedMessages[messageID] = message
			}
		}
	}
	return nil
}

func (f *fakeRepository) TouchRound(_ context.Context, roundID string, _ time.Time) error {
	f.touchMu.Lock()
	defer f.touchMu.Unlock()
	f.touches = append(f.touches, roundID)
	return nil
}

// touchCount 读心跳次数；心跳来自独立 goroutine，读侧也要加锁。
func (f *fakeRepository) touchCount() int {
	f.touchMu.Lock()
	defer f.touchMu.Unlock()
	return len(f.touches)
}

func (f *fakeRepository) ListRoundMessages(_ context.Context, roundID string) ([]conversation.Message, error) {
	items := make([]conversation.Message, 0, conversation.MaxSeats+1)
	for _, message := range f.storedMessages {
		if message.RoundID == roundID {
			items = append(items, message)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Seq < items[j].Seq })
	return items, nil
}

func (f *fakeRepository) GetRound(_ context.Context, roundID string) (conversation.Round, bool, error) {
	item, ok := f.roundStates[roundID]
	return item, ok, nil
}

func (f *fakeRepository) GetMessage(_ context.Context, messageID string) (conversation.Message, bool, error) {
	item, ok := f.storedMessages[messageID]
	return item, ok, nil
}

func (f *fakeRepository) ResumeRound(_ context.Context, roundID, messageID string, at time.Time) error {
	f.resumed = append(f.resumed, resumeCall{roundID: roundID, messageID: messageID, at: at})
	round := f.roundStates[roundID]
	round.Status = conversation.RoundGenerating
	f.roundStates[roundID] = round
	message := f.storedMessages[messageID]
	message.Status = conversation.MessageSpeaking
	f.storedMessages[messageID] = message
	return nil
}

func (f *fakeRepository) ListMessages(_ context.Context, _ string, before *int, limit int) ([]conversation.Message, error) {
	f.listCalls = append(f.listCalls, listCall{before: before, limit: limit})
	return f.listMessages, nil
}

type fakeSages struct {
	profile   app.SageProfile
	byID      map[int]app.SageProfile
	profiles  []app.SageProfile
	online    []app.SageProfile
	err       error
	calls     []int
	listCalls int
}

func (f *fakeSages) OnlineSage(_ context.Context, id int) (app.SageProfile, error) {
	f.calls = append(f.calls, id)
	if f.err != nil {
		return app.SageProfile{}, f.err
	}
	if profile, ok := f.byID[id]; ok {
		return profile, nil
	}
	return f.profile, nil
}

type fakeProfiles struct {
	completed bool
	calls     []string
	err       error
}

func (f *fakeProfiles) ProfileCompleted(_ context.Context, accountRef string) (bool, error) {
	f.calls = append(f.calls, accountRef)
	if f.err != nil {
		return false, f.err
	}
	return f.completed, nil
}

func (f *fakeSages) OnlineSages(_ context.Context) ([]app.SageProfile, error) {
	f.listCalls++
	if f.err != nil {
		return nil, f.err
	}
	if f.online != nil {
		return f.online, nil
	}
	return f.profiles, nil
}

type fakeGenerator struct {
	chunks []app.Delta
	// texts 按调用次序给每次生成不同的正文，用来分辨是第几席写的。
	texts    []string
	err      error
	requests []app.GenerateRequest
}

func (f *fakeGenerator) Generate(_ context.Context, request app.GenerateRequest) (<-chan app.Delta, error) {
	chunks := f.chunks
	if call := len(f.requests); call < len(f.texts) {
		chunks = []app.Delta{{Text: f.texts[call]}}
	}
	f.requests = append(f.requests, request)
	if f.err != nil {
		return nil, f.err
	}
	stream := make(chan app.Delta, len(chunks))
	for _, chunk := range chunks {
		stream <- chunk
	}
	close(stream)
	return stream, nil
}

type blockingGenerator struct{}

func (blockingGenerator) Generate(ctx context.Context, _ app.GenerateRequest) (<-chan app.Delta, error) {
	stream := make(chan app.Delta)
	go func() {
		stream <- app.Delta{Text: "你"}
		<-ctx.Done()
	}()
	return stream, nil
}

type fakeMatcher struct {
	ids   []int
	err   error
	calls []app.MatchRequest
}

func (f *fakeMatcher) MatchSeats(_ context.Context, request app.MatchRequest) ([]int, error) {
	f.calls = append(f.calls, request)
	if f.err != nil {
		return nil, f.err
	}
	return f.ids, nil
}

type fakeClock struct{ now time.Time }

func (f fakeClock) Now() time.Time { return f.now }

type guestQuotaCall struct {
	deviceID string
	ip       netip.Addr
	now      time.Time
}

type fakeGuestQuota struct {
	calls []guestQuotaCall
	err   error
}

func (f *fakeGuestQuota) Claim(
	_ context.Context, deviceID string, ip netip.Addr, now time.Time,
) (*app.GuestQuotaClaim, error) {
	f.calls = append(f.calls, guestQuotaCall{deviceID: deviceID, ip: ip, now: now})
	if f.err != nil {
		return nil, f.err
	}
	return &app.GuestQuotaClaim{DeviceID: deviceID, IP: ip, At: now}, nil
}

type eventRecorder struct {
	acks       []ackCall
	seatStart  []seatStartCall
	seatStarts []seatStartCall
	deltas     []string
	seatDone   []seatDoneCall
	paused     []pausedCall
	settled    []settledEvent
	failures   []failureCall
	seats      [][]app.SeatAssignment
	sequence   []string
	onDelta    func()
}

type ackCall struct {
	roundID       string
	seq           int
	userMessageID string
}

type seatStartCall struct {
	messageID string
	seat      int
	sageID    int
}

type seatDoneCall struct {
	messageID   string
	status      conversation.MessageStatus
	firstTextAt *time.Time
}

type pausedCall struct {
	roundID   string
	messageID string
}

type settledEvent struct {
	roundID      string
	status       conversation.RoundStatus
	chargedCount int
	balanceFish  *int64
}

type billingChargeCall struct {
	accountRef string
	roundID    string
	messageID  string
	at         time.Time
}

// fakeBilling 按应答记一条 40；failAt 指定第几次计费判为余额不足。
type fakeBilling struct {
	affordable     bool
	affordableErr  error
	affordableKeys []string
	balance        int64
	balanceErr     error
	balanceCalls   []string
	chargeErr      error
	failAt         int
	charges        []billingChargeCall
}

func newFakeBilling() *fakeBilling {
	return &fakeBilling{affordable: true, balance: 10_000}
}

func (f *fakeBilling) CanAfford(_ context.Context, accountRef string) (bool, error) {
	f.affordableKeys = append(f.affordableKeys, accountRef)
	if f.affordableErr != nil {
		return false, f.affordableErr
	}
	return f.affordable, nil
}

func (f *fakeBilling) ChargeAnswer(_ context.Context, accountRef, roundID, messageID string, at time.Time) (bool, error) {
	f.charges = append(f.charges, billingChargeCall{accountRef: accountRef, roundID: roundID, messageID: messageID, at: at})
	if f.chargeErr != nil {
		return false, f.chargeErr
	}
	if f.failAt > 0 && len(f.charges) == f.failAt {
		f.balance = 20
		return false, nil
	}
	f.balance -= 40
	return true, nil
}

func (f *fakeBilling) Balance(_ context.Context, accountRef string) (int64, error) {
	f.balanceCalls = append(f.balanceCalls, accountRef)
	if f.balanceErr != nil {
		return 0, f.balanceErr
	}
	return f.balance, nil
}

type failureCall struct {
	code    string
	message string
}

func (e *eventRecorder) Ack(roundID string, seq int, userMessageID string) error {
	e.acks = append(e.acks, ackCall{roundID: roundID, seq: seq, userMessageID: userMessageID})
	e.sequence = append(e.sequence, "ack")
	return nil
}

func (e *eventRecorder) Seats(assignments []app.SeatAssignment) error {
	e.seats = append(e.seats, assignments)
	e.sequence = append(e.sequence, "seats")
	return nil
}

func (e *eventRecorder) SeatStart(messageID string, seat, sageID int) error {
	call := seatStartCall{messageID: messageID, seat: seat, sageID: sageID}
	e.seatStart = append(e.seatStart, call)
	e.seatStarts = append(e.seatStarts, call)
	e.sequence = append(e.sequence, "seat_start")
	return nil
}

func (e *eventRecorder) Delta(_ string, text string) error {
	e.deltas = append(e.deltas, text)
	e.sequence = append(e.sequence, "delta")
	if e.onDelta != nil {
		e.onDelta()
	}
	return nil
}

func (e *eventRecorder) SeatDone(messageID string, status conversation.MessageStatus, firstTextAt *time.Time) error {
	e.seatDone = append(e.seatDone, seatDoneCall{messageID: messageID, status: status, firstTextAt: firstTextAt})
	e.sequence = append(e.sequence, "seat_done")
	return nil
}

func (e *eventRecorder) RoundPaused(roundID, messageID string) error {
	e.paused = append(e.paused, pausedCall{roundID: roundID, messageID: messageID})
	e.sequence = append(e.sequence, "round_paused")
	return nil
}

func (e *eventRecorder) RoundSettled(roundID string, status conversation.RoundStatus, chargedCount int, balanceFish *int64) error {
	e.settled = append(e.settled, settledEvent{roundID: roundID, status: status, chargedCount: chargedCount, balanceFish: balanceFish})
	e.sequence = append(e.sequence, "round_settled")
	return nil
}

func (e *eventRecorder) Failure(code, message string) error {
	e.failures = append(e.failures, failureCall{code: code, message: message})
	return nil
}

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func groupConversation() conversation.Conversation {
	return conversation.Conversation{
		ID: "conv-group", Kind: conversation.KindGroup,
		OwnerType: conversation.OwnerAccount, OwnerKey: "dev:demo",
		CreatedAt: testNow, LastActivityAt: testNow,
	}
}

func singleConversation() conversation.Conversation {
	sageID := 3
	return conversation.Conversation{
		ID: "conv-1", Kind: conversation.KindSingle,
		OwnerType: conversation.OwnerAccount, OwnerKey: "dev:demo",
		SageID: &sageID, CreatedAt: testNow, LastActivityAt: testNow,
	}
}

func guestConversation() conversation.Conversation {
	item := singleConversation()
	item.OwnerType = conversation.OwnerGuest
	item.OwnerKey = "device-1"
	return item
}

func councilProfiles() []app.SageProfile {
	return []app.SageProfile{
		{ID: 3, Name: "孔子", Title: "思想家", Thoughts: []string{"仁"}, Persona: "你是孔子。",
			SeaGroup: "origin", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 10},
		{ID: 4, Name: "老子", Title: "道家始祖", Thoughts: []string{"道"}, Persona: "你是老子。",
			SeaGroup: "creation", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 20},
		{ID: 1, Name: "苏格拉底", Title: "古希腊哲学家", Thoughts: []string{"认识你自己"}, Persona: "你是苏格拉底。",
			SeaGroup: "mind", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 30},
		{ID: 6, Name: "庄子", Title: "道家代表", Thoughts: []string{"逍遥"}, Persona: "你是庄子。",
			SeaGroup: "nurture", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 40},
		{ID: 15, Name: "王阳明", Title: "心学集大成者", Thoughts: []string{"知行合一"}, Persona: "你是王阳明。",
			SeaGroup: "phenomena", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 50},
		{ID: 2, Name: "亚里士多德", Title: "古希腊哲学家", Thoughts: []string{"求知"}, Persona: "你是亚里士多德。",
			SeaGroup: "order", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 60},
		{ID: 5, Name: "柏拉图", Title: "理念论者", Thoughts: []string{"理念"}, Persona: "你是柏拉图。",
			SeaGroup: "inspiration", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 70},
		{ID: 55, Name: "尼采", Title: "哲学家", Thoughts: []string{"超人"}, Persona: "你是尼采。",
			SeaGroup: "future", CharacterType: conversation.CharacterTypeOriginal, SortOrder: 80},
		{ID: 39, Name: "鲁迅", Title: "文学家", Thoughts: []string{"解剖"}, Persona: "你是鲁迅。",
			SeaGroup: conversation.SeaGroupHuman, CharacterType: conversation.CharacterTypeHuman, SortOrder: 0},
	}
}

func councilSeatIDs() []int {
	return []int{3, 4, 1, 6, 15, 2, 5, 55}
}

func seatSageIDs(seats []app.SeatAssignment) []int {
	ids := make([]int, 0, len(seats))
	for _, seat := range seats {
		ids = append(ids, seat.SageID)
	}
	return ids
}

func seatNumbers(seats []app.SeatAssignment) []int {
	numbers := make([]int, 0, len(seats))
	for _, seat := range seats {
		numbers = append(numbers, seat.Seat)
	}
	return numbers
}
