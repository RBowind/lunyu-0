package conversation_test

import (
	"context"
	"errors"
	"net/netip"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

const billingOwnerKey = "dev:acc-1"

func billingOwner() conversation.Owner {
	return conversation.Owner{Type: conversation.OwnerAccount, Key: billingOwnerKey}
}

func billingSingleConversation() conversation.Conversation {
	sageID := 3
	return conversation.Conversation{
		ID: "conv-1", Kind: conversation.KindSingle,
		OwnerType: conversation.OwnerAccount, OwnerKey: billingOwnerKey,
		SageID: &sageID, CreatedAt: testNow, LastActivityAt: testNow,
	}
}

func billingGroupConversation() conversation.Conversation {
	return conversation.Conversation{
		ID: "conv-1", Kind: conversation.KindGroup,
		OwnerType: conversation.OwnerAccount, OwnerKey: billingOwnerKey,
		CreatedAt: testNow, LastActivityAt: testNow,
	}
}

var _ = Describe("私聊按条计费", func() {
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
		repository.conversation = billingSingleConversation()
		repository.conversationFound = true
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
		profiles = &fakeProfiles{completed: true}
		billing = newFakeBilling()
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "你"}, {Text: "问的是"}}}
		sink = &eventRecorder{}
		quota = &fakeGuestQuota{}
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, &fakeMatcher{}, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		input = app.StartRoundInput{
			Owner: billingOwner(), ConversationID: "conv-1", RequestID: "req-1",
			Input: "一个人怎样才算想清楚？", Trigger: conversation.TriggerQuestion,
		}
	})

	It("首字到达时按该应答计一条，轮末下发真实余额与已计费条数", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(1))
		Expect(billing.charges[0].accountRef).To(Equal(billingOwnerKey))
		Expect(billing.charges[0].roundID).To(Equal(repository.createdRounds[0].ID))
		Expect(billing.charges[0].messageID).To(Equal(repository.createdReplies[0].ID))
		Expect(billing.charges[0].at).To(Equal(testNow))

		Expect(repository.settled.status).To(Equal(conversation.RoundSettled))
		Expect(repository.settled.chargedCount).To(Equal(1))
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].chargedCount).To(Equal(1))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(9_960)))
	})

	It("首字前失败的一轮不计费", func() {
		generator.chunks = []app.Delta{{Err: errors.New("upstream cut")}}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(BeEmpty())
		Expect(repository.settled).To(BeNil())
		Expect(sink.settled).To(BeEmpty())
	})

	It("已经出过首字再断流照计不退", func() {
		generator.chunks = []app.Delta{{Text: "你"}, {Err: errors.New("upstream cut")}}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(1))
		Expect(billing.charges[0].messageID).To(Equal(repository.createdReplies[0].ID))
		Expect(sink.settled).To(BeEmpty())
	})

	It("使用者停止时已出首字的那条照计", func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		use = app.NewStartRound(
			repository, sages, profiles, billing, blockingGenerator{}, &fakeMatcher{}, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		sink.onDelta = cancel

		Expect(use.Execute(ctx, input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(1))
	})

	It("余额不足一条时不建轮", func() {
		billing.affordable = false

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrQuotaInsufficient)).To(BeTrue())
		Expect(billing.affordableKeys).To(Equal([]string{billingOwnerKey}))
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(billing.charges).To(BeEmpty())
		Expect(sink.acks).To(BeEmpty())
	})

	It("游客不计费，轮末不下发余额", func() {
		guest := billingSingleConversation()
		guest.OwnerType = conversation.OwnerGuest
		guest.OwnerKey = "device-1"
		repository.conversation = guest
		input.Owner = conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"}
		input.GuestIP = netip.MustParseAddr("203.0.113.9")

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.affordableKeys).To(BeEmpty())
		Expect(billing.charges).To(BeEmpty())
		Expect(sink.settled[0].chargedCount).To(BeZero())
		Expect(sink.settled[0].balanceFish).To(BeNil())
	})
})

var _ = Describe("群聊按条计费", func() {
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

	online := []app.SageProfile{
		{ID: 3, Name: "孔子", Persona: "你是孔子。"},
		{ID: 4, Name: "老子", Persona: "你是老子。"},
		{ID: 1, Name: "苏格拉底", Persona: "你是苏格拉底。"},
	}

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = billingGroupConversation()
		repository.conversationFound = true
		byID := map[int]app.SageProfile{}
		for _, profile := range online {
			byID[profile.ID] = profile
		}
		sages = &fakeSages{profiles: online, byID: byID}
		profiles = &fakeProfiles{completed: true}
		billing = newFakeBilling()
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}
		sink = &eventRecorder{}
		quota = &fakeGuestQuota{}
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, &fakeMatcher{ids: []int{3, 4, 1}},
			fakeClock{now: testNow}, app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		input = app.StartRoundInput{
			Owner: billingOwner(), ConversationID: "conv-1", RequestID: "req-1",
			Input: "一个人怎样才算真的把一件事想清楚了？", Trigger: conversation.TriggerQuestion,
		}
	})

	It("每位首字各计一条，轮末条数等于已计费条数", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(3))
		Expect(repository.settled.status).To(Equal(conversation.RoundSettled))
		Expect(repository.settled.chargedCount).To(Equal(3))
		Expect(sink.settled[0].chargedCount).To(Equal(3))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(10_000 - 3*40)))
	})

	It("某位首字时余额不足：该位定稿中断、余下座位不再生成、轮直接结清为 halted", func() {
		billing.failAt = 2

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(2))
		Expect(generator.requests).To(HaveLen(2))
		Expect(repository.finalized[repository.createdReplies[0].ID]).To(Equal(conversation.MessageDone))
		Expect(repository.finalized[repository.createdReplies[1].ID]).To(Equal(conversation.MessageCut))
		Expect(repository.finalized[repository.createdReplies[2].ID]).To(Equal(conversation.MessageCut))
		Expect(repository.speaking).To(HaveLen(1))
		Expect(sink.seatDone).To(HaveLen(2))
		Expect(sink.seatDone[1].status).To(Equal(conversation.MessageCut))
		Expect(sink.seatDone[1].firstTextAt).To(BeNil())
		Expect(sink.failures).To(BeEmpty())
		Expect(repository.paused).To(BeEmpty())
		Expect(repository.settled.status).To(Equal(conversation.RoundHalted))
		Expect(repository.settled.chargedCount).To(Equal(1))
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundHalted))
		Expect(sink.settled[0].chargedCount).To(Equal(1))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(20)))
	})
})

var _ = Describe("续写不重复计费", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		billing    *fakeBilling
		generator  *fakeGenerator
		sink       *eventRecorder
		use        *app.ContinueRound
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = billingSingleConversation()
		repository.conversationFound = true
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
		billing = newFakeBilling()
		billing.balance = 9_960
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "问的是"}}}
		sink = &eventRecorder{}
		use = app.NewContinueRound(repository, sages, billing, generator, fakeClock{now: testNow}, app.StreamConfig{})

		sageID := 3
		seat := 1
		at := testNow
		repository.roundStates["round-1"] = conversation.Round{
			ID: "round-1", ConversationID: "conv-1", Seq: 1, RequestID: "req-1",
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundPaused, ChargedCount: 1, CreatedAt: testNow, UpdatedAt: testNow,
		}
		repository.storedMessages["reply-1"] = conversation.Message{
			ID: "reply-1", ConversationID: "conv-1", RoundID: "round-1", Seq: 2,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Content: "你", Status: conversation.MessageCut, FirstTextAt: &at, CreatedAt: testNow,
		}
	})

	It("续写完只结清，不再扣也不再计", func() {
		Expect(use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: billingOwner(), RoundID: "round-1", Action: app.ContinueRetry, MessageID: "reply-1",
		}, sink)).To(Succeed())

		Expect(billing.charges).To(BeEmpty())
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].chargedCount).To(Equal(1))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(9_960)))
	})

	It("就这样吧结清时也带上余额", func() {
		Expect(use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: billingOwner(), RoundID: "round-1", Action: app.ContinueNext,
		}, sink)).To(Succeed())

		Expect(billing.charges).To(BeEmpty())
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(9_960)))
	})
})
