package conversation_test

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var _ = Describe("开一轮私聊", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		profiles   *fakeProfiles
		billing    *fakeBilling
		generator  *fakeGenerator
		sink       *eventRecorder
		quota      *fakeGuestQuota
		use        *app.StartRound
		owner      conversation.Owner
		input      app.StartRoundInput
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = singleConversation()
		repository.conversationFound = true
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
		profiles = &fakeProfiles{completed: true}
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "你"}, {Text: "问的是"}, {Text: "什么"}}}
		sink = &eventRecorder{}
		quota = &fakeGuestQuota{}
		billing = newFakeBilling()
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, &fakeMatcher{}, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
		input = app.StartRoundInput{
			Owner: owner, ConversationID: "conv-1", RequestID: "req-1",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
		}
	})

	It("按 ack、逐片正文、定稿、结清的次序推进", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.acks).To(HaveLen(1))
		Expect(sink.acks[0].seq).To(Equal(1))
		Expect(sink.acks[0].userMessageID).To(Equal(repository.createdUsers[0].ID))
		Expect(sink.deltas).To(Equal([]string{"你", "问的是", "什么"}))
		Expect(sink.failures).To(BeEmpty())
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageDone))
		Expect(sink.seatDone[0].firstTextAt).NotTo(BeNil())
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundSettled))

		replyID := repository.createdReplies[0].ID
		Expect(repository.storedMessages[replyID].Content).To(Equal("你问的是什么"))
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageDone))
		Expect(repository.speaking).To(HaveKey(replyID))
		Expect(repository.settled).NotTo(BeNil())
		Expect(repository.paused).To(BeEmpty())
	})

	It("超过上限的输入按一千字截断后落库", func() {
		input.Input = strings.Repeat("论", conversation.MaxInputRunes+7)

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect([]rune(repository.createdRounds[0].UserInput)).To(HaveLen(conversation.MaxInputRunes))
		Expect([]rune(repository.createdUsers[0].Content)).To(HaveLen(conversation.MaxInputRunes))
	})

	It("同一请求重复提交返回轮在生成且不重复建轮", func() {
		repository.rounds["conv-1|req-1"] = conversation.Round{ID: "round-old"}

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(sink.acks).To(BeEmpty())
	})

	It("会话已有生成中的轮时返回轮在生成", func() {
		repository.generating = true

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
		Expect(repository.createRoundCalls).To(BeZero())
	})

	It("会话不属于当前归属方时按不存在处理", func() {
		input.Owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:other"}

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrConversationNotFound)).To(BeTrue())
		Expect(repository.createRoundCalls).To(BeZero())
	})

	It("本轮只接受提问触发", func() {
		input.Trigger = conversation.TriggerMention

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrUnsupportedTrigger)).To(BeTrue())
	})

	It("空输入与空请求标识都被拒绝", func() {
		empty := input
		empty.Input = "   \n"
		Expect(errors.Is(use.Execute(context.Background(), empty, sink), app.ErrInvalidInput)).To(BeTrue())

		noRequest := input
		noRequest.RequestID = ""
		Expect(errors.Is(use.Execute(context.Background(), noRequest, sink), app.ErrInvalidInput)).To(BeTrue())
	})

	It("资料没填完时拒绝开轮，不建轮也不写任何东西", func() {
		profiles.completed = false

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrProfileIncomplete)).To(BeTrue())
		Expect(profiles.calls).To(Equal([]string{"dev:demo"}))
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(sink.acks).To(BeEmpty())
		Expect(sink.settled).To(BeEmpty())
	})

	It("游客不经过资料关", func() {
		guest := singleConversation()
		guest.OwnerType = conversation.OwnerGuest
		guest.OwnerKey = "guest-1"
		repository.conversation = guest
		input.Owner = conversation.Owner{Type: conversation.OwnerGuest, Key: "guest-1"}
		input.GuestIP = netip.MustParseAddr("203.0.113.9")
		profiles.completed = false

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(profiles.calls).To(BeEmpty())
		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("guest-1"))
		Expect(quota.calls[0].ip.IsValid()).To(BeTrue())
		Expect(sink.acks).To(HaveLen(1))
	})

	It("资料关查询出错时原样上报且不建轮", func() {
		profiles.err = errors.New("db down")

		err := use.Execute(context.Background(), input, sink)

		Expect(err).To(MatchError("db down"))
		Expect(repository.createRoundCalls).To(BeZero())
	})

	It("首字前上游中断时该条定稿为中断、轮暂停且不发结清", func() {
		generator.chunks = []app.Delta{{Err: errors.New("upstream cut")}}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.seatDone[0].firstTextAt).To(BeNil())
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.failures[0].code).To(Equal("UPSTREAM_FAILED"))
		Expect(sink.settled).To(BeEmpty())
		replyID := repository.createdReplies[0].ID
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(repository.createdRounds[0].ID))
		// 暂停以 round_paused 事件声明，客户端不再靠 seat_done 猜。
		Expect(sink.paused).To(HaveLen(1))
		Expect(sink.paused[0].roundID).To(Equal(repository.createdRounds[0].ID))
		Expect(sink.paused[0].messageID).To(Equal(replyID))
	})

	It("上游直接失败时同样定稿为中断并暂停", func() {
		generator.err = errors.New("dial failed")

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.settled).To(BeEmpty())
		Expect(repository.finalized[repository.createdReplies[0].ID]).To(Equal(conversation.MessageCut))
	})

	It("空应答按首字前失败处理", func() {
		generator.chunks = nil

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.deltas).To(BeEmpty())
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.settled).To(BeEmpty())
	})

	It("使用者停止时按已出正文定稿并暂停，不结清", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		use = app.NewStartRound(
			repository, sages, profiles, billing, blockingGenerator{}, &fakeMatcher{}, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		sink.onDelta = cancel

		Expect(use.Execute(ctx, input, sink)).To(Succeed())

		Expect(sink.deltas).To(Equal([]string{"你"}))
		replyID := repository.createdReplies[0].ID
		Expect(repository.storedMessages[replyID].Content).To(Equal("你"))
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(repository.createdRounds[0].ID))
		Expect(sink.settled).To(BeEmpty())
	})

	It("首个字到达时写入计费依据的时间且只写一次", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.speaking).To(HaveLen(1))
		Expect(*sink.seatDone[0].firstTextAt).To(Equal(testNow))
	})
})
var _ = Describe("游客次数闸门", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		profiles   *fakeProfiles
		billing    *fakeBilling
		generator  *fakeGenerator
		sink       *eventRecorder
		quota      *fakeGuestQuota
		use        *app.StartRound
		input      app.StartRoundInput
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = guestConversation()
		repository.conversationFound = true
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
		profiles = &fakeProfiles{completed: true}
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "你"}}}
		sink = &eventRecorder{}
		quota = &fakeGuestQuota{}
		billing = newFakeBilling()
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, &fakeMatcher{}, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"},
			ConversationID: "conv-1", RequestID: "req-1",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
			GuestIP: netip.MustParseAddr("203.0.113.9"),
		}
	})

	It("游客开轮扣一次，带上设备标识、出口地址与业务时间", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("device-1"))
		Expect(quota.calls[0].ip).To(Equal(netip.MustParseAddr("203.0.113.9")))
		Expect(quota.calls[0].now).To(Equal(testNow))
		Expect(repository.createRoundCalls).To(Equal(1))
	})

	It("账号开轮不碰游客计数", func() {
		account := singleConversation()
		repository.conversation = account
		input.Owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(quota.calls).To(BeEmpty())
		Expect(repository.createRoundCalls).To(Equal(1))
	})

	It("次数用尽时不建轮也不发事件", func() {
		quota.err = app.ErrGuestExhausted

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrGuestExhausted)).To(BeTrue())
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(sink.acks).To(BeEmpty())
		Expect(sink.deltas).To(BeEmpty())
	})

	It("重复请求先返回 409，不消耗次数", func() {
		repository.rounds["conv-1|req-1"] = conversation.Round{ID: "round-old"}

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
		Expect(quota.calls).To(BeEmpty())
	})

	It("同会话已有生成中的轮先返回 409，不消耗次数", func() {
		repository.generating = true

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
		Expect(quota.calls).To(BeEmpty())
	})

	It("出口地址缺失时拒绝且不消耗次数", func() {
		input.GuestIP = netip.Addr{}

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
		Expect(quota.calls).To(BeEmpty())
		Expect(repository.createRoundCalls).To(BeZero())
	})
})

var _ = Describe("游客次数与会话类型无关", func() {
	now := testNow

	It("群聊每开一轮只扣 1 次，与阵容人数无关", func() {
		quota := &fakeGuestQuota{}
		gate := app.NewGuestRoundQuota(quota, fakeClock{now: now})
		sageID := 3
		group := conversation.Conversation{
			ID: "conv-group", Kind: conversation.KindGroup,
			OwnerType: conversation.OwnerGuest, OwnerKey: "device-1",
			Seats: []int{sageID, 5, 7, 9, 11},
		}

		claim, err := gate.Claim(context.Background(), group, netip.MustParseAddr("203.0.113.9"))

		Expect(err).NotTo(HaveOccurred())
		Expect(claim).NotTo(BeNil())
		Expect(claim.DeviceID).To(Equal("device-1"))
		Expect(claim.At).To(Equal(now))
		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("device-1"))
		Expect(quota.calls[0].now).To(Equal(now))
	})

	It("账号会话不扣次数", func() {
		quota := &fakeGuestQuota{}
		gate := app.NewGuestRoundQuota(quota, fakeClock{now: now})

		claim, err := gate.Claim(context.Background(), singleConversation(), netip.MustParseAddr("203.0.113.9"))

		Expect(err).NotTo(HaveOccurred())
		Expect(claim).To(BeNil())
		Expect(quota.calls).To(BeEmpty())
	})

	It("出口地址无效时拒绝且不扣次数", func() {
		quota := &fakeGuestQuota{}
		gate := app.NewGuestRoundQuota(quota, fakeClock{now: now})

		claim, err := gate.Claim(context.Background(), guestConversation(), netip.Addr{})

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
		Expect(claim).To(BeNil())
		Expect(quota.calls).To(BeEmpty())
	})
})
