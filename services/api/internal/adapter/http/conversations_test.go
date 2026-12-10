package http_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	apihandler "lunyu/internal/adapter/http"
	"lunyu/internal/adapter/llm/fake"
	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

type fakeStore struct {
	mu               sync.Mutex
	conversations    map[string]conversation.Conversation
	latest           conversation.Conversation
	latestFound      bool
	roundsByKey      map[string]conversation.Round
	generating       map[string]string
	rounds           map[string]conversation.Round
	messages         map[string]conversation.Message
	messageOrder     []string
	list             []conversation.Message
	listCalls        int
	finalized        map[string]conversation.MessageStatus
	paused           []string
	pausedCharged    []int
	reopened         []string
	halted           []string
	settled          map[string]conversation.RoundStatus
	charged          map[string]int
	resumed          []string
	latestRound      conversation.Round
	latestRoundFound bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		conversations: map[string]conversation.Conversation{},
		roundsByKey:   map[string]conversation.Round{},
		generating:    map[string]string{},
		rounds:        map[string]conversation.Round{},
		messages:      map[string]conversation.Message{},
		finalized:     map[string]conversation.MessageStatus{},
		settled:       map[string]conversation.RoundStatus{},
		charged:       map[string]int{},
	}
}

func (s *fakeStore) FindLatestSingle(_ context.Context, _ conversation.Owner, _ int) (conversation.Conversation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest, s.latestFound, nil
}

func (s *fakeStore) CreateConversation(_ context.Context, item conversation.Conversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conversations[item.ID] = item
	if item.Kind == conversation.KindSingle {
		s.latest = item
		s.latestFound = true
	}
	return nil
}

func (s *fakeStore) GetConversation(_ context.Context, id string) (conversation.Conversation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.conversations[id]
	return item, ok, nil
}

func (s *fakeStore) LatestRound(_ context.Context, _ string) (conversation.Round, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latestRound, s.latestRoundFound, nil
}

func (s *fakeStore) FindRoundByRequestID(_ context.Context, conversationID, requestID string) (conversation.Round, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.roundsByKey[conversationID+"|"+requestID]
	return item, ok, nil
}

func (s *fakeStore) GetRound(_ context.Context, roundID string) (conversation.Round, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.rounds[roundID]
	return item, ok, nil
}

func (s *fakeStore) GetMessage(_ context.Context, messageID string) (conversation.Message, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.messages[messageID]
	return item, ok, nil
}

func (s *fakeStore) ResumeRound(_ context.Context, roundID, messageID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resumed = append(s.resumed, roundID)
	round := s.rounds[roundID]
	round.Status = conversation.RoundGenerating
	s.rounds[roundID] = round
	message := s.messages[messageID]
	message.Status = conversation.MessageSpeaking
	s.messages[messageID] = message
	return nil
}

func (s *fakeStore) HasGeneratingRound(_ context.Context, conversationID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.generating[conversationID]
	return ok, nil
}

func (s *fakeStore) CreateRound(_ context.Context, round conversation.Round, user, reply conversation.Message, _ *app.GuestQuotaClaim) (conversation.Round, conversation.Message, conversation.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := round.ConversationID + "|" + round.RequestID
	if _, exists := s.roundsByKey[key]; exists {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, app.ErrRoundInProgress
	}
	if _, exists := s.generating[round.ConversationID]; exists {
		return conversation.Round{}, conversation.Message{}, conversation.Message{}, app.ErrRoundInProgress
	}
	round.Seq = len(s.rounds) + 1
	user.Seq = len(s.messageOrder) + 1
	reply.Seq = user.Seq + 1
	s.rounds[round.ID] = round
	s.roundsByKey[key] = round
	s.generating[round.ConversationID] = round.ID
	s.messages[user.ID] = user
	s.messages[reply.ID] = reply
	s.messageOrder = append(s.messageOrder, user.ID, reply.ID)
	return round, user, reply, nil
}

func (s *fakeStore) CreateGroupRound(_ context.Context, round conversation.Round, user conversation.Message, replies []conversation.Message, seats []int, _ *app.GuestQuotaClaim) (conversation.Round, conversation.Message, []conversation.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := round.ConversationID + "|" + round.RequestID
	if _, exists := s.roundsByKey[key]; exists {
		return conversation.Round{}, conversation.Message{}, nil, app.ErrRoundInProgress
	}
	if _, exists := s.generating[round.ConversationID]; exists {
		return conversation.Round{}, conversation.Message{}, nil, app.ErrRoundInProgress
	}
	item := s.conversations[round.ConversationID]
	item.Seats = seats
	s.conversations[round.ConversationID] = item
	round.Seq = len(s.rounds) + 1
	user.Seq = len(s.messageOrder) + 1
	s.rounds[round.ID] = round
	s.roundsByKey[key] = round
	s.generating[round.ConversationID] = round.ID
	s.messages[user.ID] = user
	s.messageOrder = append(s.messageOrder, user.ID)
	for index := range replies {
		replies[index].Seq = user.Seq + 1 + index
		s.messages[replies[index].ID] = replies[index]
		s.messageOrder = append(s.messageOrder, replies[index].ID)
	}
	return round, user, replies, nil
}

func (s *fakeStore) MarkMessageSpeaking(_ context.Context, messageID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.messages[messageID]
	item.Status = conversation.MessageSpeaking
	item.FirstTextAt = &at
	s.messages[messageID] = item
	return nil
}

func (s *fakeStore) AppendMessageText(_ context.Context, messageID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := s.messages[messageID]
	item.Content += text
	s.messages[messageID] = item
	return nil
}

func (s *fakeStore) FinalizeMessage(_ context.Context, messageID string, status conversation.MessageStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finalized[messageID] = status
	item := s.messages[messageID]
	item.Status = status
	s.messages[messageID] = item
	return nil
}

func (s *fakeStore) SettleRound(_ context.Context, roundID string, status conversation.RoundStatus, chargedCount int, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	round := s.rounds[roundID]
	delete(s.generating, round.ConversationID)
	s.settled[roundID] = status
	s.charged[roundID] = chargedCount
	return nil
}

func (s *fakeStore) PauseRound(_ context.Context, roundID string, chargedCount int, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	round := s.rounds[roundID]
	round.Status = conversation.RoundPaused
	round.ChargedCount = chargedCount
	s.rounds[roundID] = round
	delete(s.generating, round.ConversationID)
	s.paused = append(s.paused, roundID)
	s.pausedCharged = append(s.pausedCharged, chargedCount)
	return nil
}

func (s *fakeStore) ReopenRound(_ context.Context, roundID string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	round := s.rounds[roundID]
	round.Status = conversation.RoundGenerating
	s.rounds[roundID] = round
	s.reopened = append(s.reopened, roundID)
	return nil
}

func (s *fakeStore) ReclaimStaleRounds(
	_ context.Context, conversationID string, staleBefore, at time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, round := range s.rounds {
		if round.ConversationID != conversationID {
			continue
		}
		stale := round.Status == conversation.RoundGenerating && round.UpdatedAt.Before(staleBefore)
		if round.Status != conversation.RoundPaused && !stale {
			continue
		}
		round.Status = conversation.RoundHalted
		round.SettledAt = &at
		s.rounds[id] = round
		delete(s.generating, round.ConversationID)
		s.halted = append(s.halted, id)
		for messageID, message := range s.messages {
			if message.RoundID == id &&
				(message.Status == conversation.MessageThinking || message.Status == conversation.MessageSpeaking) {
				message.Status = conversation.MessageCut
				s.messages[messageID] = message
			}
		}
	}
	return nil
}

func (s *fakeStore) TouchRound(_ context.Context, _ string, _ time.Time) error {
	return nil
}

func (s *fakeStore) ListRoundMessages(_ context.Context, roundID string) ([]conversation.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]conversation.Message, 0, conversation.MaxSeats+1)
	for _, message := range s.messages {
		if message.RoundID == roundID {
			items = append(items, message)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Seq < items[j].Seq })
	return items, nil
}

func (s *fakeStore) ListMessages(_ context.Context, _ string, _ *int, _ int) ([]conversation.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	return s.list, nil
}

func (s *fakeStore) snapshotMessage(id string) conversation.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.messages[id]
}

func (s *fakeStore) pauseCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.paused)
}

func (s *fakeStore) roundCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rounds)
}

func (s *fakeStore) settledCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.settled)
}

type staticSages struct {
	profile app.SageProfile
	online  []app.SageProfile
	byID    map[int]app.SageProfile
	err     error
}

func (s staticSages) OnlineSage(_ context.Context, sageID int) (app.SageProfile, error) {
	if s.err != nil {
		return app.SageProfile{}, s.err
	}
	if profile, ok := s.byID[sageID]; ok {
		return profile, nil
	}
	if s.profile.ID == 0 {
		for _, profile := range s.online {
			return profile, nil
		}
	}
	return s.profile, nil
}

type staticProfiles struct {
	completed bool
	err       error
}

func (s staticProfiles) ProfileCompleted(_ context.Context, _ string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	return s.completed, nil
}

func (s staticSages) OnlineSages(_ context.Context) ([]app.SageProfile, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.online, nil
}

func newConversationAPI(
	store *fakeStore,
	sages app.SageDirectory,
	profiles app.ProfileGate,
	generator app.Generator,
	matcher app.SeatMatcher,
) *httptest.Server {
	return newConversationAPIWithQuota(store, sages, profiles, generator, matcher, &stubGuestQuota{})
}

func newConversationAPIWithQuota(
	store *fakeStore,
	sages app.SageDirectory,
	profiles app.ProfileGate,
	generator app.Generator,
	matcher app.SeatMatcher,
	quota app.GuestQuota,
) *httptest.Server {
	return newConversationAPIWithBilling(store, sages, profiles, generator, matcher, quota, newTestBilling())
}

func newConversationAPIWithBilling(
	store *fakeStore,
	sages app.SageDirectory,
	profiles app.ProfileGate,
	generator app.Generator,
	matcher app.SeatMatcher,
	quota app.GuestQuota,
	billing app.Billing,
) *httptest.Server {
	return httptest.NewServer(
		newConversationHandlerWithBilling(store, sages, profiles, generator, matcher, quota, billing),
	)
}

func newConversationHandler(
	store *fakeStore,
	sages app.SageDirectory,
	profiles app.ProfileGate,
	generator app.Generator,
	matcher app.SeatMatcher,
	quota app.GuestQuota,
) http.Handler {
	return newConversationHandlerWithBilling(store, sages, profiles, generator, matcher, quota, newTestBilling())
}

func newConversationHandlerWithBilling(
	store *fakeStore,
	sages app.SageDirectory,
	profiles app.ProfileGate,
	generator app.Generator,
	matcher app.SeatMatcher,
	quota app.GuestQuota,
	billing app.Billing,
) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	useCases := apihandler.ConversationUseCases{
		Open:     app.NewOpenConversation(store, sages, fixedClock{}),
		Messages: app.NewListMessages(store),
		Rounds: app.NewStartRound(
			store, sages, profiles, billing, generator, matcher, fixedClock{},
			app.NewGuestRoundQuota(quota, fixedClock{}),
			app.StreamConfig{Logger: logger},
		),
		Continue: app.NewContinueRound(store, sages, billing, generator, fixedClock{},
			app.StreamConfig{Logger: logger}),
	}
	return apihandler.NewServerWithConversations(&fakeLister{}, &fakeReady{}, useCases, logger).
		WithDevAuth(true).
		Handler()
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }

// testBilling 按真实余额判够不够一条，用来测开轮前 409 与首字时余额不足。
type testBilling struct {
	mu      sync.Mutex
	balance int64
}

func newTestBilling() *testBilling {
	return &testBilling{balance: 10_000}
}

func (b *testBilling) setBalance(balance int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.balance = balance
}

func (b *testBilling) CanAfford(_ context.Context, _ string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.balance >= 40, nil
}

func (b *testBilling) ChargeAnswer(_ context.Context, _, _, _ string, _ time.Time) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.balance < 40 {
		return false, nil
	}
	b.balance -= 40
	return true, nil
}

func (b *testBilling) Balance(_ context.Context, _ string) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.balance, nil
}

type quotaCall struct {
	deviceID string
	ip       netip.Addr
	now      time.Time
}

type stubGuestQuota struct {
	calls []quotaCall
	err   error
}

func (s *stubGuestQuota) Claim(
	_ context.Context, deviceID string, ip netip.Addr, now time.Time,
) (*app.GuestQuotaClaim, error) {
	s.calls = append(s.calls, quotaCall{deviceID: deviceID, ip: ip, now: now})
	if s.err != nil {
		return nil, s.err
	}
	return &app.GuestQuotaClaim{DeviceID: deviceID, IP: ip, At: now}, nil
}

func singleRow() conversation.Conversation {
	sageID := 3
	return conversation.Conversation{
		ID: "conv-1", Kind: conversation.KindSingle,
		OwnerType: conversation.OwnerAccount, OwnerKey: "demo",
		SageID: &sageID,
	}
}

func guestRow(deviceID string) conversation.Conversation {
	item := singleRow()
	item.ID = "conv-guest"
	item.OwnerType = conversation.OwnerGuest
	item.OwnerKey = deviceID
	return item
}

func postJSON(url, body string, headers map[string]string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	return http.DefaultClient.Do(request)
}

type sseEvent struct {
	Name string
	Data map[string]any
}

func readSSE(response *http.Response) ([]sseEvent, error) {
	reader := bufio.NewReader(response.Body)
	events := make([]sseEvent, 0, 8)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				return events, nil
			}
			return nil, err
		}
		line = strings.TrimRight(line, "\n")
		if !strings.HasPrefix(line, "event: ") {
			continue
		}
		event := sseEvent{Name: strings.TrimPrefix(line, "event: ")}
		dataLine, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimRight(dataLine, "\n"), "data: ")), &event.Data); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
}

var _ = Describe("会话接口", func() {
	var (
		store *fakeStore
		api   *httptest.Server
	)

	accountHeaders := map[string]string{"Authorization": "Bearer dev:demo"}

	BeforeEach(func() {
		store = newFakeStore()
		store.conversations["conv-1"] = singleRow()
		api = newConversationAPI(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
		)
	})

	AfterEach(func() {
		api.Close()
	})

	It("没有会话时新建并按归属方与智者返回", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":3}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		var body struct {
			ConversationID string `json:"conversationId"`
			Kind           string `json:"kind"`
			Seats          []int  `json:"seats"`
			Created        bool   `json:"created"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.ConversationID).NotTo(BeEmpty())
		Expect(body.Kind).To(Equal("single"))
		Expect(body.Created).To(BeTrue())
		Expect(body.Seats).To(BeNil())
	})

	It("同一对归属方与智者再进一次时复用会话", func() {
		first, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":3}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		_ = first.Body.Close()
		second, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":3}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = second.Body.Close() }()

		var body struct {
			Created bool `json:"created"`
		}
		Expect(json.NewDecoder(second.Body).Decode(&body)).To(Succeed())
		Expect(body.Created).To(BeFalse())
	})

	It("智者不在线时返回 SAGE_OFFLINE", func() {
		api.Close()
		api = newConversationAPI(store, staticSages{err: app.ErrSageOffline},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}))

		response, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":99}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusNotFound))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("SAGE_OFFLINE"))
	})

	It("没有凭证也没有游客标识时返回 401", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":3}`, nil)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusUnauthorized))
	})

	It("游客标识写进会话归属", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"single","sageId":3}`,
			map[string]string{"X-Guest-Id": "device-1"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		var body struct {
			ConversationID string `json:"conversationId"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())

		store.mu.Lock()
		item := store.conversations[body.ConversationID]
		store.mu.Unlock()
		Expect(item.OwnerType).To(Equal(conversation.OwnerGuest))
		Expect(item.OwnerKey).To(Equal("device-1"))
	})

	It("历史按契约返回 items、nextBefore 与 hasMore", func() {
		before := 59
		store.list = []conversation.Message{
			{ID: "m88", Seq: 88, Role: conversation.RoleSage, Content: "正文", Status: conversation.MessageDone},
		}
		request, err := http.NewRequest(http.MethodGet, api.URL+"/api/v1/conversations/conv-1/messages?before=59&limit=30", nil)
		Expect(err).NotTo(HaveOccurred())
		request.Header.Set("Authorization", "Bearer dev:demo")
		response, err := http.DefaultClient.Do(request)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		var body struct {
			Items []struct {
				ID      string `json:"id"`
				Seq     int    `json:"seq"`
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"items"`
			NextBefore *int `json:"nextBefore"`
			HasMore    bool `json:"hasMore"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Items).To(HaveLen(1))
		Expect(body.Items[0].Seq).To(Equal(88))
		Expect(body.NextBefore).NotTo(BeNil())
		Expect(*body.NextBefore).To(Equal(88))
		Expect(body.HasMore).To(BeFalse())
		_ = before
	})

	It("limit 超过上限时返回 400 INVALID_INPUT", func() {
		request, err := http.NewRequest(http.MethodGet,
			api.URL+"/api/v1/conversations/conv-1/messages?limit=101", nil)
		Expect(err).NotTo(HaveOccurred())
		request.Header.Set("Authorization", "Bearer dev:demo")
		response, err := http.DefaultClient.Do(request)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["code"]).To(Equal("INVALID_INPUT"))
	})

	It("会话不属于当前归属方时返回 404", func() {
		request, err := http.NewRequest(http.MethodGet, api.URL+"/api/v1/conversations/conv-1/messages", nil)
		Expect(err).NotTo(HaveOccurred())
		request.Header.Set("Authorization", "Bearer dev:other")
		response, err := http.DefaultClient.Do(request)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusNotFound))
	})

	It("一轮按 ack、正文、定稿、结清依次送达", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-1","input":"一个人怎样才算想清楚？","trigger":"question"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		Expect(response.Header.Get("Content-Type")).To(ContainSubstring("text/event-stream"))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		Expect(events[0].Name).To(Equal("ack"))
		Expect(events[0].Data["seq"]).To(BeNumerically("==", 1))
		var text strings.Builder
		var seatDone map[string]any
		var settled map[string]any
		for _, event := range events {
			switch event.Name {
			case "delta":
				text.WriteString(event.Data["text"].(string))
			case "seat_done":
				seatDone = event.Data
			case "round_settled":
				settled = event.Data
			}
		}
		Expect(text.String()).To(ContainSubstring("一个人怎样才算想清楚"))
		Expect(seatDone).NotTo(BeNil())
		Expect(seatDone["status"]).To(Equal("done"))
		Expect(seatDone["firstTextAt"]).NotTo(BeNil())
		Expect(settled).NotTo(BeNil())
		Expect(settled["status"]).To(Equal("settled"))
		Expect(settled["chargedCount"]).To(BeNumerically("==", 1))
		Expect(settled["balanceFish"]).To(BeNumerically("==", 9_960))
	})

	It("同一请求重复提交返回 409 ROUND_IN_PROGRESS", func() {
		store.roundsByKey["conv-1|req-1"] = conversation.Round{ID: "round-old"}

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-1","input":"再问一次"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusConflict))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("ROUND_IN_PROGRESS"))
	})

	It("同会话已有生成中的轮时返回 409", func() {
		store.generating["conv-1"] = "round-running"

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-2","input":"再问一次"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusConflict))
	})

	It("余额不足一条时开轮返回 409 QUOTA_INSUFFICIENT 且不建轮", func() {
		billing := newTestBilling()
		billing.setBalance(20)
		lowAPI := newConversationAPIWithBilling(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			&stubGuestQuota{}, billing,
		)
		defer lowAPI.Close()

		response, err := postJSON(lowAPI.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-1","input":"一个人怎样才算想清楚？","trigger":"question"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusConflict))
		var body struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("QUOTA_INSUFFICIENT"))
		Expect(body.Message).To(Equal("鱼元余额不足"))

		store.mu.Lock()
		created := len(store.rounds)
		messages := len(store.messages)
		store.mu.Unlock()
		Expect(created).To(BeZero())
		Expect(messages).To(BeZero())
	})

	It("资料没填完时开轮返回 403 PROFILE_INCOMPLETE 且不建轮", func() {
		api.Close()
		api = newConversationAPI(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子"}},
			staticProfiles{completed: false},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}))

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			"{\"requestId\":\"req-profile\",\"input\":\"还没填资料\"}", accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusForbidden))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("PROFILE_INCOMPLETE"))
		Expect(store.roundCount()).To(BeZero())
	})

	It("空输入返回 400 INVALID_INPUT", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-3","input":"   "}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
	})

	It("首字前失败时以 seat_done(cut) 与 error 收尾，轮暂停", func() {
		api.Close()
		api = newConversationAPI(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond, Empty: true}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond, Empty: true}))

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-4","input":"会失败的一问"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		Expect(events[len(events)-3].Name).To(Equal("seat_done"))
		Expect(events[len(events)-3].Data["status"]).To(Equal("cut"))
		Expect(events[len(events)-2].Name).To(Equal("round_paused"))
		Expect(events[len(events)-2].Data["roundId"]).NotTo(BeEmpty())
		Expect(events[len(events)-2].Data["messageId"]).NotTo(BeEmpty())
		Expect(events[len(events)-1].Name).To(Equal("error"))
		Expect(events[len(events)-1].Data["code"]).To(Equal("UPSTREAM_FAILED"))
		Expect(store.pauseCount()).To(Equal(1))
		Expect(store.settledCount()).To(BeZero())
	})

	It("续写暂停轮按 seat_start、正文、定稿、结清依次送达", func() {
		at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		sageID := 3
		store.rounds["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundPaused, ChargedCount: 1,
		}
		store.messages["reply-1"] = conversation.Message{
			ID: "reply-1", ConversationID: "conv-1", RoundID: "round-1",
			Role: conversation.RoleSage, SageID: &sageID, Content: "你", Status: conversation.MessageCut,
			FirstTextAt: &at,
		}
		before := len(store.messageOrder)

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue",
			`{"action":"retry","messageId":"reply-1"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		Expect(response.Header.Get("Content-Type")).To(ContainSubstring("text/event-stream"))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())
		Expect(events[0].Name).To(Equal("seat_start"))
		Expect(events[0].Data["messageId"]).To(Equal("reply-1"))
		Expect(events[0].Data["seat"]).To(BeNumerically("==", 1))

		var text strings.Builder
		var seatDone map[string]any
		var settled map[string]any
		for _, event := range events {
			switch event.Name {
			case "delta":
				text.WriteString(event.Data["text"].(string))
			case "seat_done":
				seatDone = event.Data
			case "round_settled":
				settled = event.Data
			}
		}
		Expect(events[len(events)-2].Name).To(Equal("seat_done"))
		Expect(events[len(events)-1].Name).To(Equal("round_settled"))
		Expect(text.String()).NotTo(BeEmpty())
		Expect(seatDone["status"]).To(Equal("done"))
		Expect(seatDone["messageId"]).To(Equal("reply-1"))
		Expect(settled["status"]).To(Equal("settled"))
		Expect(settled["chargedCount"]).To(BeNumerically("==", 1))
		Expect(len(store.messageOrder)).To(Equal(before))
		Expect(store.resumed).To(Equal([]string{"round-1"}))
		message := store.snapshotMessage("reply-1")
		Expect(message.Content).To(Equal("你" + text.String()))
		Expect(message.Status).To(Equal(conversation.MessageDone))
	})

	It("就这样吧只结清本轮，应答保持中断", func() {
		sageID := 3
		store.rounds["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", Status: conversation.RoundPaused, ChargedCount: 1,
		}
		store.messages["reply-1"] = conversation.Message{
			ID: "reply-1", ConversationID: "conv-1", RoundID: "round-1",
			Role: conversation.RoleSage, SageID: &sageID, Content: "你", Status: conversation.MessageCut,
		}
		before := len(store.messageOrder)

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue", `{"action":"next"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())
		Expect(events).To(HaveLen(1))
		Expect(events[0].Name).To(Equal("round_settled"))
		Expect(events[0].Data["status"]).To(Equal("settled"))
		Expect(store.settled["round-1"]).To(Equal(conversation.RoundSettled))
		Expect(store.resumed).To(BeEmpty())
		Expect(len(store.messageOrder)).To(Equal(before))
		Expect(store.snapshotMessage("reply-1").Status).To(Equal(conversation.MessageCut))
	})

	It("轮不在暂停态时返回 409 ROUND_NOT_PAUSED", func() {
		store.rounds["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", Status: conversation.RoundSettled,
		}

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue", `{"action":"next"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusConflict))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("ROUND_NOT_PAUSED"))
	})

	It("应答不属于该轮时返回 404 MESSAGE_NOT_FOUND", func() {
		sageID := 3
		store.rounds["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", Status: conversation.RoundPaused,
		}
		store.messages["reply-9"] = conversation.Message{
			ID: "reply-9", RoundID: "round-other", Role: conversation.RoleSage,
			SageID: &sageID, Status: conversation.MessageCut,
		}

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue",
			`{"action":"retry","messageId":"reply-9"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusNotFound))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("MESSAGE_NOT_FOUND"))
	})

	seedPausedGroup := func() {
		store.conversations["conv-1"] = conversation.Conversation{
			ID: "conv-1", Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "demo",
			Seats: []int{3, 4, 1, 6, 15, 2, 5, 55},
		}
		at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		store.rounds["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", Seq: 1,
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundPaused, ChargedCount: 1,
		}
		seed := func(id string, seq, sageID, seat int, content string, status conversation.MessageStatus, first *time.Time) {
			sage := sageID
			order := seat
			store.messages[id] = conversation.Message{
				ID: id, ConversationID: "conv-1", RoundID: "round-1", Seq: seq,
				Role: conversation.RoleSage, SageID: &sage, SeatOrder: &order,
				Content: content, Status: status, FirstTextAt: first,
			}
		}
		seed("reply-1", 2, 3, 1, "仁者爱人。", conversation.MessageDone, &at)
		seed("reply-2", 3, 4, 2, "道可", conversation.MessageCut, &at)
		seed("reply-3", 4, 1, 3, "", conversation.MessageThinking, nil)
	}

	It("群聊重试续写同一条并按座位顺序跑完余下座位", func() {
		seedPausedGroup()
		before := len(store.messageOrder)

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue",
			`{"action":"retry","messageId":"reply-2"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		var starts []map[string]any
		var dones []map[string]any
		var settled map[string]any
		for _, event := range events {
			switch event.Name {
			case "seat_start":
				starts = append(starts, event.Data)
			case "seat_done":
				dones = append(dones, event.Data)
			case "round_settled":
				settled = event.Data
			}
		}
		Expect(starts).To(HaveLen(2))
		Expect(starts[0]["messageId"]).To(Equal("reply-2"))
		Expect(starts[0]["seat"]).To(BeNumerically("==", 2))
		Expect(starts[0]["sageId"]).To(BeNumerically("==", 4))
		Expect(starts[1]["messageId"]).To(Equal("reply-3"))
		Expect(starts[1]["seat"]).To(BeNumerically("==", 3))
		Expect(dones).To(HaveLen(2))
		Expect(dones[0]["status"]).To(Equal("done"))
		Expect(dones[1]["status"]).To(Equal("done"))
		Expect(settled["status"]).To(Equal("settled"))
		Expect(settled["chargedCount"]).To(BeNumerically("==", 2))
		Expect(store.resumed).To(Equal([]string{"round-1"}))
		Expect(store.settled["round-1"]).To(Equal(conversation.RoundSettled))
		Expect(len(store.messageOrder)).To(Equal(before))
		Expect(store.snapshotMessage("reply-2").Status).To(Equal(conversation.MessageDone))
		Expect(store.snapshotMessage("reply-3").Status).To(Equal(conversation.MessageDone))
	})

	It("群聊让下一位接着只跑余下座位并结清", func() {
		seedPausedGroup()
		before := len(store.messageOrder)

		response, err := postJSON(api.URL+"/api/v1/rounds/round-1/continue", `{"action":"next"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		var starts []map[string]any
		var settled map[string]any
		for _, event := range events {
			switch event.Name {
			case "seat_start":
				starts = append(starts, event.Data)
			case "round_settled":
				settled = event.Data
			}
		}
		Expect(starts).To(HaveLen(1))
		Expect(starts[0]["messageId"]).To(Equal("reply-3"))
		Expect(settled["status"]).To(Equal("settled"))
		Expect(settled["chargedCount"]).To(BeNumerically("==", 2))
		Expect(store.reopened).To(Equal([]string{"round-1"}))
		Expect(store.resumed).To(BeEmpty())
		message := store.snapshotMessage("reply-2")
		Expect(message.Status).To(Equal(conversation.MessageCut))
		Expect(message.Content).To(Equal("道可"))
		Expect(len(store.messageOrder)).To(Equal(before))
	})

	It("使用者断开事件流后服务端定稿为中断并暂停", func() {
		api.Close()
		api = newConversationAPI(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}))

		ctx, cancel := context.WithCancel(context.Background())
		request, err := http.NewRequestWithContext(ctx, http.MethodPost,
			api.URL+"/api/v1/conversations/conv-1/rounds",
			strings.NewReader(`{"requestId":"req-5","input":"讲到一半我就停"}`))
		Expect(err).NotTo(HaveOccurred())
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer dev:demo")
		response, err := http.DefaultClient.Do(request)
		Expect(err).NotTo(HaveOccurred())
		reader := bufio.NewReader(response.Body)
		sawDelta := false
		for !sawDelta {
			line, readErr := reader.ReadString('\n')
			Expect(readErr).NotTo(HaveOccurred())
			if strings.HasPrefix(line, "event: delta") {
				sawDelta = true
			}
		}

		cancel()
		_ = response.Body.Close()

		Eventually(store.pauseCount, 2*time.Second, 10*time.Millisecond).Should(Equal(1))
		Expect(store.settledCount()).To(BeZero())
		store.mu.Lock()
		var reply conversation.Message
		for _, item := range store.messages {
			if item.Role == conversation.RoleSage {
				reply = item
			}
		}
		status := store.finalized[reply.ID]
		store.mu.Unlock()
		Expect(reply.Content).NotTo(BeEmpty())
		Expect(status).To(Equal(conversation.MessageCut))
	})
})

var _ = Describe("游客次数接口", func() {
	var (
		store *fakeStore
		quota *stubGuestQuota
		api   *httptest.Server
	)

	accountHeaders := map[string]string{"Authorization": "Bearer dev:demo"}

	BeforeEach(func() {
		store = newFakeStore()
		store.conversations["conv-1"] = singleRow()
		store.conversations["conv-guest"] = guestRow("device-1")
		quota = &stubGuestQuota{}
		api = newConversationAPIWithQuota(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			quota,
		)
	})

	AfterEach(func() {
		api.Close()
	})

	It("按网关注入的出口地址扣一次游客次数", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-guest/rounds",
			`{"requestId":"req-1","input":"一个人怎样才算想清楚？"}`,
			map[string]string{"X-Guest-Id": "device-1", "X-Forwarded-For": "203.0.113.9, 10.0.0.1"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())
		Expect(events[0].Name).To(Equal("ack"))
		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("device-1"))
		Expect(quota.calls[0].ip).To(Equal(netip.MustParseAddr("203.0.113.9")))
		Expect(quota.calls[0].now).To(Equal(fixedClock{}.Now()))
	})

	It("没有 X-Forwarded-For 时用 X-Real-IP", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-guest/rounds",
			`{"requestId":"req-2","input":"出口用真实地址"}`,
			map[string]string{"X-Guest-Id": "device-1", "X-Real-IP": "198.51.100.7"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		_, err = readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].ip).To(Equal(netip.MustParseAddr("198.51.100.7")))
	})

	It("游客次数用尽返回 429 GUEST_EXHAUSTED 且不建轮", func() {
		quota.err = app.ErrGuestExhausted

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-guest/rounds",
			`{"requestId":"req-3","input":"第四问"}`,
			map[string]string{"X-Guest-Id": "device-1"})
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusTooManyRequests))
		var body struct {
			Code string `json:"code"`
		}
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body.Code).To(Equal("GUEST_EXHAUSTED"))
		store.mu.Lock()
		rounds := len(store.rounds)
		store.mu.Unlock()
		Expect(rounds).To(BeZero())
	})

	It("账号请求不走游客计数", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-4","input":"账号问一句"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()
		_, err = readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		Expect(quota.calls).To(BeEmpty())
	})

	It("没有可用出口地址时拒绝且不建轮", func() {
		handler := newConversationHandler(store,
			staticSages{profile: app.SageProfile{ID: 3, Name: "孔子"}},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}), quota)
		request := httptest.NewRequest(http.MethodPost, "/api/v1/conversations/conv-guest/rounds",
			strings.NewReader(`{"requestId":"req-5","input":"没有出口地址"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Guest-Id", "device-1")
		request.Header.Set("X-Forwarded-For", "not-an-ip")
		request.RemoteAddr = ""
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, request)

		Expect(recorder.Code).To(Equal(http.StatusBadRequest))
		Expect(quota.calls).To(BeEmpty())
		store.mu.Lock()
		rounds := len(store.rounds)
		store.mu.Unlock()
		Expect(rounds).To(BeZero())
	})
})

var _ = Describe("群聊接口", func() {
	var (
		store *fakeStore
		api   *httptest.Server
	)

	accountHeaders := map[string]string{"Authorization": "Bearer dev:demo"}

	online := []app.SageProfile{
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
	}

	newGroupAPI := func(matcher app.SeatMatcher) *httptest.Server {
		byID := map[int]app.SageProfile{}
		for _, profile := range online {
			byID[profile.ID] = profile
		}
		return newConversationAPI(store, staticSages{online: online, byID: byID},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}), matcher)
	}

	// seedSettledRound 布置一场已经开过一轮的群聊：阵容定下，上一轮的话题可查。
	seedSettledRound := func(seats []int, topic string) {
		store.mu.Lock()
		defer store.mu.Unlock()
		group := store.conversations["conv-group"]
		group.Seats = seats
		store.conversations["conv-group"] = group
		store.latestRound = conversation.Round{
			ID: "round-prev", ConversationID: "conv-group", Seq: 1, RequestID: "req-prev",
			Trigger: conversation.TriggerQuestion, UserInput: topic, Status: conversation.RoundSettled,
		}
		store.latestRoundFound = true
	}

	BeforeEach(func() {
		store = newFakeStore()
		store.conversations["conv-group"] = conversation.Conversation{
			ID: "conv-group", Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerAccount, OwnerKey: "demo",
		}
		api = newGroupAPI(fake.New(fake.Config{FirstTokenDelay: time.Millisecond}))
	})

	AfterEach(func() {
		api.Close()
	})

	It("群聊新建返回 created 且阵容为空", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations", `{"kind":"group"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["conversationId"]).NotTo(BeEmpty())
		Expect(body["kind"]).To(Equal("group"))
		Expect(body["created"]).To(BeTrue())
		Expect(body["seats"]).To(BeNil())
	})

	It("一轮先发阵容，再按座位顺序逐位发正文与定稿", func() {
		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-1","input":"一个人怎样才算真的把一件事想清楚了？"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(events)).To(BeNumerically(">=", 2))
		Expect(events[0].Name).To(Equal("ack"))
		Expect(events[1].Name).To(Equal("seats"))

		rawSeats, ok := events[1].Data["seats"].([]any)
		Expect(ok).To(BeTrue())
		Expect(len(rawSeats)).To(Equal(conversation.CouncilSeats))

		for index, raw := range rawSeats {
			seat := raw.(map[string]any)
			Expect(seat["seat"]).To(BeNumerically("==", index+1))
			Expect(seat["sageId"]).NotTo(BeNil())
		}

		names := map[int]string{}
		for _, profile := range online {
			names[profile.ID] = profile.Name
		}

		starts := 0
		var open string
		var seatMessages []string
		texts := map[string]*strings.Builder{}
		deltasByMessage := map[string]int{}
		doneByMessage := map[string]string{}
		for _, event := range events {
			switch event.Name {
			case "seat_start":
				// 同一时刻只有一处正在说：上一位没定稿就不会有下一位开口。
				Expect(open).To(BeEmpty(), "上一位还没说完就开了下一位")
				starts++
				open = event.Data["messageId"].(string)
				seatMessages = append(seatMessages, open)
				texts[open] = &strings.Builder{}
				Expect(event.Data["seat"]).To(BeNumerically("==", starts))
			case "delta":
				Expect(event.Data["messageId"]).To(Equal(open))
				messageID := event.Data["messageId"].(string)
				deltasByMessage[messageID]++
				texts[messageID].WriteString(event.Data["text"].(string))
			case "seat_done":
				Expect(event.Data["messageId"]).To(Equal(open))
				messageID := event.Data["messageId"].(string)
				doneByMessage[messageID] = event.Data["status"].(string)
				open = ""
			}
		}
		Expect(open).To(BeEmpty())
		Expect(starts).To(Equal(len(rawSeats)))
		Expect(deltasByMessage).To(HaveLen(len(rawSeats)))
		for messageID, count := range deltasByMessage {
			Expect(count).To(BeNumerically(">", 0))
			Expect(doneByMessage[messageID]).To(Equal("done"))
		}
		// 后一席的正文里带着前一席的话，说明前序正文确实进了提示词。
		for index := 1; index < len(seatMessages); index++ {
			previousSageID := int(rawSeats[index-1].(map[string]any)["sageId"].(float64))
			current := texts[seatMessages[index]].String()
			Expect(current).To(ContainSubstring("前面说到："))
			Expect(current).To(ContainSubstring(names[previousSageID]))
		}

		last := events[len(events)-1]
		Expect(last.Name).To(Equal("round_settled"))
		Expect(last.Data["status"]).To(Equal("settled"))
		Expect(last.Data["chargedCount"]).To(BeNumerically("==", len(rawSeats)))
		Expect(last.Data["balanceFish"]).To(BeNumerically("==", 10_000-40*len(rawSeats)))

		store.mu.Lock()
		stored := store.conversations["conv-group"]
		store.mu.Unlock()
		Expect(stored.Seats).To(HaveLen(len(rawSeats)))
	})

	It("某位首字时余额不足：该位中断、余下座位不再生成、轮 halted 带余额与条数", func() {
		billing := newTestBilling()
		billing.setBalance(40)
		lowAPI := newConversationAPIWithBilling(store, staticSages{online: online},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			&stubGuestQuota{}, billing,
		)
		defer lowAPI.Close()

		response, err := postJSON(lowAPI.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-1","input":"一个人怎样才算真的把一件事想清楚了？"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		starts := 0
		var settled map[string]any
		for _, event := range events {
			switch event.Name {
			case "seat_start":
				starts++
			case "round_settled":
				settled = event.Data
			}
		}
		Expect(starts).To(Equal(2))
		Expect(settled).NotTo(BeNil())
		Expect(settled["status"]).To(Equal("halted"))
		Expect(settled["chargedCount"]).To(BeNumerically("==", 1))
		Expect(settled["balanceFish"]).To(BeNumerically("==", 0))

		store.mu.Lock()
		defer store.mu.Unlock()
		statuses := make([]conversation.RoundStatus, 0, len(store.settled))
		for _, status := range store.settled {
			statuses = append(statuses, status)
		}
		Expect(statuses).To(ConsistOf(conversation.RoundHalted))
		Expect(store.charged).To(HaveLen(1))
		for _, count := range store.charged {
			Expect(count).To(Equal(1))
		}
	})

	It("匹配不到时返回 422 MATCH_EMPTY，且该轮不落库", func() {
		api.Close()
		byID := map[int]app.SageProfile{}
		short := online[:7]
		for _, profile := range short {
			byID[profile.ID] = profile
		}
		api = newConversationAPI(store, staticSages{online: short, byID: byID},
			staticProfiles{completed: true},
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}),
			fake.New(fake.Config{FirstTokenDelay: time.Millisecond}))

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-empty","input":"一个人怎样才算真的把一件事想清楚了？"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusUnprocessableEntity))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["code"]).To(Equal("MATCH_EMPTY"))

		store.mu.Lock()
		rounds := len(store.rounds)
		messages := len(store.messages)
		stored := store.conversations["conv-group"]
		store.mu.Unlock()
		Expect(rounds).To(BeZero())
		Expect(messages).To(BeZero())
		Expect(stored.Seats).To(BeEmpty())
	})

	It("追问沿用当轮阵容：不发阵容，全部座位重新应答，按条扣费", func() {
		seedSettledRound([]int{3, 4, 1, 6, 15, 2, 5, 55}, "一个人怎样才算真的把一件事想清楚了？")

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-followup","input":"那要怎么做到？","trigger":"followup"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())
		Expect(events[0].Name).To(Equal("ack"))
		Expect(events[1].Name).To(Equal("seat_start"))

		var started []map[string]any
		for _, event := range events {
			Expect(event.Name).NotTo(Equal("seats"))
			if event.Name == "seat_start" {
				started = append(started, event.Data)
			}
		}
		Expect(started).To(HaveLen(conversation.CouncilSeats))
		Expect(started[0]["sageId"]).To(BeNumerically("==", 3))
		Expect(started[1]["sageId"]).To(BeNumerically("==", 4))
		Expect(started[2]["sageId"]).To(BeNumerically("==", 1))
		Expect(started[3]["sageId"]).To(BeNumerically("==", 6))

		last := events[len(events)-1]
		Expect(last.Name).To(Equal("round_settled"))
		Expect(last.Data["chargedCount"]).To(BeNumerically("==", conversation.CouncilSeats))
		Expect(last.Data["balanceFish"]).To(BeNumerically("==", 10_000-40*conversation.CouncilSeats))

		store.mu.Lock()
		stored := store.conversations["conv-group"]
		var storedRound conversation.Round
		for _, item := range store.rounds {
			storedRound = item
		}
		store.mu.Unlock()
		Expect(stored.Seats).To(Equal([]int{3, 4, 1, 6, 15, 2, 5, 55}))
		Expect(storedRound.Trigger).To(Equal(conversation.TriggerFollowup))
	})

	It("点名只由被点的一位应答一次，阵容不变也不新增座位", func() {
		seedSettledRound([]int{3, 4, 1, 6, 15, 2, 5, 55}, "一个人怎样才算真的把一件事想清楚了？")

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-mention","input":"老子，你怎么看？","trigger":"mention","mentionSageId":4}`,
			accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusOK))
		events, err := readSSE(response)
		Expect(err).NotTo(HaveOccurred())

		var started []map[string]any
		for _, event := range events {
			Expect(event.Name).NotTo(Equal("seats"))
			if event.Name == "seat_start" {
				started = append(started, event.Data)
			}
		}
		Expect(started).To(HaveLen(1))
		Expect(started[0]["sageId"]).To(BeNumerically("==", 4))
		Expect(started[0]["seat"]).To(BeNumerically("==", 2))

		last := events[len(events)-1]
		Expect(last.Name).To(Equal("round_settled"))
		Expect(last.Data["chargedCount"]).To(BeNumerically("==", 1))
		Expect(last.Data["balanceFish"]).To(BeNumerically("==", 10_000-40))

		store.mu.Lock()
		stored := store.conversations["conv-group"]
		var storedRound conversation.Round
		for _, item := range store.rounds {
			storedRound = item
		}
		store.mu.Unlock()
		Expect(stored.Seats).To(Equal([]int{3, 4, 1, 6, 15, 2, 5, 55}))
		Expect(storedRound.Trigger).To(Equal(conversation.TriggerMention))
		Expect(storedRound.MentionSageID).NotTo(BeNil())
		Expect(*storedRound.MentionSageID).To(Equal(4))
	})

	It("被点的不在当轮阵容里时返回 400 INVALID_INPUT，且该轮不落库不扣费", func() {
		seedSettledRound([]int{3, 4, 1, 6, 15, 2, 5, 55}, "一个人怎样才算真的把一件事想清楚了？")

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-mention","input":"这位怎么看？","trigger":"mention","mentionSageId":39}`,
			accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["code"]).To(Equal("INVALID_INPUT"))
		Expect(body["message"]).To(Equal("被点者不在这一轮的阵容里"))

		store.mu.Lock()
		rounds := len(store.rounds)
		charged := len(store.charged)
		store.mu.Unlock()
		Expect(rounds).To(BeZero())
		Expect(charged).To(BeZero())
	})

	It("点名不带被点者时返回 400 INVALID_INPUT", func() {
		seedSettledRound([]int{3, 4, 1, 6, 15, 2, 5, 55}, "一个人怎样才算真的把一件事想清楚了？")

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-group/rounds",
			`{"requestId":"req-mention","input":"你怎么看？","trigger":"mention"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["code"]).To(Equal("INVALID_INPUT"))
	})

	It("私聊不接受追问与点名，仍返回 400 UNSUPPORTED_REQUEST", func() {
		store.mu.Lock()
		store.conversations["conv-1"] = singleRow()
		store.mu.Unlock()

		response, err := postJSON(api.URL+"/api/v1/conversations/conv-1/rounds",
			`{"requestId":"req-followup","input":"那要怎么做到？","trigger":"followup"}`, accountHeaders)
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = response.Body.Close() }()

		Expect(response.StatusCode).To(Equal(http.StatusBadRequest))
		var body map[string]any
		Expect(json.NewDecoder(response.Body).Decode(&body)).To(Succeed())
		Expect(body["code"]).To(Equal("UNSUPPORTED_REQUEST"))
	})
})
