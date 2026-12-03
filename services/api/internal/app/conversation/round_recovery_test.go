package conversation_test

import (
	"context"
	"net/netip"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

// silentGenerator 建好流后一直不送正文，用来触发首字超时；取消上下文后自行退出。
type silentGenerator struct{}

func (silentGenerator) Generate(ctx context.Context, _ app.GenerateRequest) (<-chan app.Delta, error) {
	stream := make(chan app.Delta)
	go func() {
		defer close(stream)
		<-ctx.Done()
	}()
	return stream, nil
}

func newStartRoundForTest(
	repository *fakeRepository,
	generator app.Generator,
	config app.StreamConfig,
) *app.StartRound {
	sages := &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
	return app.NewStartRound(
		repository, sages, &fakeProfiles{completed: true}, newFakeBilling(), generator, &fakeMatcher{},
		fakeClock{now: testNow}, app.NewGuestRoundQuota(&fakeGuestQuota{}, fakeClock{now: testNow}), config,
	)
}

var _ = Describe("残留轮回收", func() {
	var (
		repository *fakeRepository
		sink       *eventRecorder
		input      app.StartRoundInput
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = singleConversation()
		repository.conversationFound = true
		sink = &eventRecorder{}
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-1", RequestID: "req-new",
			Input: "换一个话题", Trigger: conversation.TriggerQuestion,
		}
	})

	It("把超时的生成中轮提前终止后照常开新轮", func() {
		repository.generating = true
		repository.roundStates["round-stale"] = conversation.Round{
			ID: "round-stale", ConversationID: "conv-1", Status: conversation.RoundGenerating,
			CreatedAt: testNow, UpdatedAt: testNow.Add(-3 * time.Minute),
		}
		use := newStartRoundForTest(repository, &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, app.StreamConfig{})

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.reclaims).To(HaveLen(1))
		Expect(repository.reclaims[0].conversationID).To(Equal("conv-1"))
		Expect(repository.reclaims[0].staleBefore).To(Equal(testNow.Add(-app.StaleRoundAfter)))
		Expect(repository.halted).To(ContainElement("round-stale"))
		Expect(repository.createRoundCalls).To(Equal(1))
	})

	It("未超时的生成中轮不回收，开轮照旧被拒", func() {
		repository.generating = true
		repository.roundStates["round-live"] = conversation.Round{
			ID: "round-live", ConversationID: "conv-1", Status: conversation.RoundGenerating,
			CreatedAt: testNow, UpdatedAt: testNow.Add(-30 * time.Second),
		}
		use := newStartRoundForTest(repository, &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, app.StreamConfig{})

		err := use.Execute(context.Background(), input, sink)

		Expect(err).To(Equal(app.ErrRoundInProgress))
		Expect(repository.halted).To(BeEmpty())
		Expect(repository.createRoundCalls).To(BeZero())
	})

	It("暂停轮与超时轮一并回收，未定稿应答定稿为中断", func() {
		repository.roundStates["round-paused"] = conversation.Round{
			ID: "round-paused", ConversationID: "conv-1", Status: conversation.RoundPaused,
			CreatedAt: testNow, UpdatedAt: testNow,
		}
		repository.storedMessages["message-paused"] = conversation.Message{
			ID: "message-paused", ConversationID: "conv-1", RoundID: "round-paused",
			Role: conversation.RoleSage, Status: conversation.MessageThinking,
		}
		use := newStartRoundForTest(repository, &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, app.StreamConfig{})

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.halted).To(ContainElement("round-paused"))
		Expect(repository.storedMessages["message-paused"].Status).To(Equal(conversation.MessageCut))
	})
})

var _ = Describe("流式超时", func() {
	var (
		repository *fakeRepository
		sink       *eventRecorder
		input      app.StartRoundInput
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = singleConversation()
		repository.conversationFound = true
		sink = &eventRecorder{}
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-1", RequestID: "req-timeout",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
		}
	})

	It("首字超时按首字前失败处理：该条中断、轮暂停、不计费", func() {
		use := newStartRoundForTest(repository, silentGenerator{}, app.StreamConfig{
			FirstTokenTimeout: 20 * time.Millisecond,
		})

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.seatDone[0].firstTextAt).To(BeNil())
		Expect(sink.paused).To(HaveLen(1))
		Expect(repository.finalized[repository.createdReplies[0].ID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(repository.createdRounds[0].ID))
		Expect(repository.settled).To(BeNil())
	})

	It("整体超时按连接断开处理：已写正文保留、轮暂停", func() {
		use := newStartRoundForTest(repository, blockingGenerator{}, app.StreamConfig{
			TotalTimeout: 30 * time.Millisecond,
		})

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.deltas).To(Equal([]string{"你"}))
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.seatDone[0].firstTextAt).NotTo(BeNil())
		Expect(sink.paused).To(HaveLen(1))
		Expect(repository.paused).To(ContainElement(repository.createdRounds[0].ID))
		Expect(repository.settled).To(BeNil())
	})

	It("生成期间按心跳刷新 updated_at", func() {
		use := newStartRoundForTest(repository, blockingGenerator{}, app.StreamConfig{
			HeartbeatInterval: 5 * time.Millisecond,
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- use.Execute(ctx, input, sink) }()

		Eventually(repository.touchCount, time.Second, 5*time.Millisecond).Should(BeNumerically(">=", 2))
		cancel()
		Eventually(done, time.Second).Should(Receive(BeNil()))
		Expect(repository.touches[0]).To(Equal(repository.createdRounds[0].ID))
	})
})

var _ = Describe("游客次数凭据", func() {
	var (
		repository *fakeRepository
		quota      *fakeGuestQuota
		sink       *eventRecorder
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		sink = &eventRecorder{}
		quota = &fakeGuestQuota{}
	})

	It("游客开轮把设备与出口带进建轮事务", func() {
		guest := guestConversation()
		repository.conversation = guest
		repository.conversationFound = true
		use := app.NewStartRound(
			repository, &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子"}}, &fakeProfiles{},
			newFakeBilling(), &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, &fakeMatcher{},
			fakeClock{now: testNow}, app.NewGuestRoundQuota(quota, fakeClock{now: testNow}), app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"},
			ConversationID: "conv-1", RequestID: "req-guest",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
			GuestIP: netip.MustParseAddr("203.0.113.9"),
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.guestClaims).To(HaveLen(1))
		Expect(repository.guestClaims[0]).NotTo(BeNil())
		Expect(repository.guestClaims[0].DeviceID).To(Equal("device-1"))
		Expect(repository.guestClaims[0].IP).To(Equal(netip.MustParseAddr("203.0.113.9")))
		Expect(repository.guestClaims[0].At).To(Equal(testNow))
	})

	It("账号开轮不带扣减凭据", func() {
		repository.conversation = singleConversation()
		repository.conversationFound = true
		use := app.NewStartRound(
			repository, &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子"}}, &fakeProfiles{completed: true},
			newFakeBilling(), &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, &fakeMatcher{},
			fakeClock{now: testNow}, app.NewGuestRoundQuota(quota, fakeClock{now: testNow}), app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-1", RequestID: "req-account",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
		}, sink)

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.guestClaims).To(HaveLen(1))
		Expect(repository.guestClaims[0]).To(BeNil())
	})

	It("次数用尽时在建轮前被拒，不建轮也不写凭据", func() {
		guest := guestConversation()
		repository.conversation = guest
		repository.conversationFound = true
		quota.err = app.ErrGuestExhausted
		use := app.NewStartRound(
			repository, &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子"}}, &fakeProfiles{},
			newFakeBilling(), &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}, &fakeMatcher{},
			fakeClock{now: testNow}, app.NewGuestRoundQuota(quota, fakeClock{now: testNow}), app.StreamConfig{},
		)

		err := use.Execute(context.Background(), app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"},
			ConversationID: "conv-1", RequestID: "req-exhausted",
			Input: "第四问", Trigger: conversation.TriggerQuestion,
			GuestIP: netip.MustParseAddr("203.0.113.9"),
		}, sink)

		Expect(err).To(Equal(app.ErrGuestExhausted))
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(repository.guestClaims).To(BeEmpty())
	})
})
