package conversation_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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
	speaking          map[string]time.Time
}

type listCall struct {
	before *int
	limit  int
}

type settledCall struct {
	roundID      string
	status       conversation.RoundStatus
	chargedCount int
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		rounds:         map[string]conversation.Round{},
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

func (f *fakeRepository) FindRoundByRequestID(_ context.Context, conversationID, requestID string) (conversation.Round, bool, error) {
	item, ok := f.rounds[conversationID+"|"+requestID]
	return item, ok, nil
}

func (f *fakeRepository) HasGeneratingRound(_ context.Context, _ string) (bool, error) {
	return f.generating, nil
}

func (f *fakeRepository) CreateRound(_ context.Context, round conversation.Round, user, reply conversation.Message) (conversation.Round, conversation.Message, conversation.Message, error) {
	f.createRoundCalls++
	if f.createRoundErr != nil {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, f.createRoundErr
	}
	round.Seq = 1
	user.Seq = 1
	reply.Seq = 2
	f.createdRounds = append(f.createdRounds, round)
	f.createdUsers = append(f.createdUsers, user)
	f.createdReplies = append(f.createdReplies, reply)
	f.storedMessages[reply.ID] = reply
	return round, user, reply, nil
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
	return nil
}

func (f *fakeRepository) PauseRound(_ context.Context, roundID string, _ time.Time) error {
	f.paused = append(f.paused, roundID)
	return nil
}

func (f *fakeRepository) ListMessages(_ context.Context, _ string, before *int, limit int) ([]conversation.Message, error) {
	f.listCalls = append(f.listCalls, listCall{before: before, limit: limit})
	return f.listMessages, nil
}

type fakeSages struct {
	profile app.SageProfile
	err     error
	calls   []int
}

func (f *fakeSages) OnlineSage(_ context.Context, id int) (app.SageProfile, error) {
	f.calls = append(f.calls, id)
	if f.err != nil {
		return app.SageProfile{}, f.err
	}
	return f.profile, nil
}

type fakeGenerator struct {
	chunks []app.Delta
	err    error
}

func (f *fakeGenerator) Generate(_ context.Context, _ app.GenerateRequest) (<-chan app.Delta, error) {
	if f.err != nil {
		return nil, f.err
	}
	stream := make(chan app.Delta, len(f.chunks))
	for _, chunk := range f.chunks {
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

func (f *fakeGuestQuota) Consume(_ context.Context, deviceID string, ip netip.Addr, now time.Time) error {
	f.calls = append(f.calls, guestQuotaCall{deviceID: deviceID, ip: ip, now: now})
	return f.err
}

type eventRecorder struct {
	acks     []ackCall
	deltas   []string
	seatDone []seatDoneCall
	settled  []settledEvent
	failures []failureCall
	onDelta  func()
}

type ackCall struct {
	roundID       string
	seq           int
	userMessageID string
}

type seatDoneCall struct {
	messageID   string
	status      conversation.MessageStatus
	firstTextAt *time.Time
}

type settledEvent struct {
	roundID      string
	status       conversation.RoundStatus
	chargedCount int
}

type failureCall struct {
	code    string
	message string
}

func (e *eventRecorder) Ack(roundID string, seq int, userMessageID string) error {
	e.acks = append(e.acks, ackCall{roundID: roundID, seq: seq, userMessageID: userMessageID})
	return nil
}

func (e *eventRecorder) Delta(_ string, text string) error {
	e.deltas = append(e.deltas, text)
	if e.onDelta != nil {
		e.onDelta()
	}
	return nil
}

func (e *eventRecorder) SeatDone(messageID string, status conversation.MessageStatus, firstTextAt *time.Time) error {
	e.seatDone = append(e.seatDone, seatDoneCall{messageID: messageID, status: status, firstTextAt: firstTextAt})
	return nil
}

func (e *eventRecorder) RoundSettled(roundID string, status conversation.RoundStatus, chargedCount int) error {
	e.settled = append(e.settled, settledEvent{roundID: roundID, status: status, chargedCount: chargedCount})
	return nil
}

func (e *eventRecorder) Failure(code, message string) error {
	e.failures = append(e.failures, failureCall{code: code, message: message})
	return nil
}

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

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
