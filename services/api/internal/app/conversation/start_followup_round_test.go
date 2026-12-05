package conversation_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var _ = Describe("追问与点名", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		generator  *fakeGenerator
		matcher    *fakeMatcher
		profiles   *fakeProfiles
		billing    *fakeBilling
		sink       *eventRecorder
		use        *app.StartRound
		input      app.StartRoundInput
	)

	online := councilProfiles()
	previousTopic := "一个人怎样才算真的把一件事想清楚了？"

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = groupConversation()
		repository.conversation.Seats = councilSeatIDs()
		repository.conversationFound = true
		repository.latestRound = conversation.Round{
			ID: "round-1", ConversationID: "conv-group", Seq: 1, RequestID: "req-1",
			Trigger: conversation.TriggerQuestion, UserInput: previousTopic,
			Status: conversation.RoundSettled, ChargedCount: 3,
		}
		repository.latestRoundFound = true
		byID := map[int]app.SageProfile{}
		for _, profile := range online {
			byID[profile.ID] = profile
		}
		sages = &fakeSages{profiles: online, byID: byID}
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}
		matcher = &fakeMatcher{ids: councilSeatIDs()}
		profiles = &fakeProfiles{completed: true}
		billing = newFakeBilling()
		sink = &eventRecorder{}
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, matcher, fakeClock{now: testNow},
			app.NewGuestRoundQuota(&fakeGuestQuota{}, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-group", RequestID: "req-2",
			Input: "那要怎么做到？", Trigger: conversation.TriggerFollowup,
		}
	})

	It("追问沿用当轮阵容，全部座位重新应答，不再选人也不再发阵容", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(matcher.calls).To(BeEmpty())
		Expect(sink.seats).To(BeEmpty())
		Expect(sink.sequence).To(Equal([]string{
			"ack",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"seat_start", "delta", "seat_done",
			"round_settled",
		}))
		startedIDs := make([]int, 0, len(sink.seatStarts))
		startedSeats := make([]int, 0, len(sink.seatStarts))
		for _, start := range sink.seatStarts {
			startedIDs = append(startedIDs, start.sageID)
			startedSeats = append(startedSeats, start.seat)
		}
		Expect(startedIDs).To(Equal(councilSeatIDs()))
		Expect(startedSeats).To(Equal([]int{1, 2, 3, 4, 5, 6, 7, 8}))
		Expect(repository.createdGroupSeats[0]).To(Equal(councilSeatIDs()))
		Expect(repository.createdRounds[0].Trigger).To(Equal(conversation.TriggerFollowup))
	})

	It("追问的生成请求带上上一轮话题与当轮阵容", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(generator.requests).To(HaveLen(conversation.CouncilSeats))
		for _, request := range generator.requests {
			Expect(request.Context).NotTo(BeNil())
			Expect(request.Context.Trigger).To(Equal(conversation.TriggerFollowup))
			Expect(request.Context.Topic).To(Equal(previousTopic))
			Expect(request.Context.Seats).To(Equal([]string{"孔子", "老子", "苏格拉底", "庄子", "王阳明", "亚里士多德", "柏拉图", "尼采"}))
			Expect(request.Input).To(Equal(input.Input))
			Expect(request.GroupRules).To(Equal(app.GroupCouncilRules))
		}
	})

	It("追问按本轮应答条数计费，轮末一次刷新余额", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(conversation.CouncilSeats))
		Expect(billing.balance).To(Equal(int64(10_000 - 40*conversation.CouncilSeats)))
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].chargedCount).To(Equal(conversation.CouncilSeats))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(10_000 - 40*conversation.CouncilSeats)))
		Expect(billing.balanceCalls).To(HaveLen(1))
	})

	It("点名只由被点的一位应答一次，阵容不变也不新增座位", func() {
		mentioned := 4
		input.Trigger = conversation.TriggerMention
		input.MentionSageID = &mentioned
		input.Input = "老子，你怎么看？"

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(matcher.calls).To(BeEmpty())
		Expect(sink.seats).To(BeEmpty())
		Expect(sink.sequence).To(Equal([]string{"ack", "seat_start", "delta", "seat_done", "round_settled"}))
		Expect(sink.seatStarts).To(HaveLen(1))
		Expect(sink.seatStarts[0].sageID).To(Equal(4))
		Expect(sink.seatStarts[0].seat).To(Equal(2))
		Expect(generator.requests).To(HaveLen(1))
		Expect(generator.requests[0].Sage.Name).To(Equal("老子"))
		Expect(generator.requests[0].Context).NotTo(BeNil())
		Expect(generator.requests[0].Context.Trigger).To(Equal(conversation.TriggerMention))
		Expect(generator.requests[0].Context.Seats).To(Equal([]string{"孔子", "老子", "苏格拉底", "庄子", "王阳明", "亚里士多德", "柏拉图", "尼采"}))
		Expect(repository.createdGroupSeats[0]).To(Equal(councilSeatIDs()))
		Expect(repository.createdRounds[0].MentionSageID).NotTo(BeNil())
		Expect(*repository.createdRounds[0].MentionSageID).To(Equal(4))
		replies := repository.groupReplies[0]
		Expect(replies).To(HaveLen(1))
		Expect(replies[0].SeatOrder).NotTo(BeNil())
		Expect(*replies[0].SeatOrder).To(Equal(2))
	})

	It("点名按一条应答计费，轮末一次刷新余额", func() {
		mentioned := 4
		input.Trigger = conversation.TriggerMention
		input.MentionSageID = &mentioned

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(billing.charges).To(HaveLen(1))
		Expect(sink.settled[0].chargedCount).To(Equal(1))
		Expect(sink.settled[0].balanceFish).NotTo(BeNil())
		Expect(*sink.settled[0].balanceFish).To(Equal(int64(10_000 - 40)))
		Expect(billing.balanceCalls).To(HaveLen(1))
	})

	It("被点的不在当轮阵容里时拒绝，且不落库不扣费", func() {
		mentioned := 39
		input.Trigger = conversation.TriggerMention
		input.MentionSageID = &mentioned

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrMentionNotInSeats)).To(BeTrue())
		Expect(repository.groupRoundCalls).To(BeZero())
		Expect(sink.acks).To(BeEmpty())
		Expect(generator.requests).To(BeEmpty())
		Expect(billing.charges).To(BeEmpty())
	})

	It("点名必须给出被点者，追问不许给被点者", func() {
		input.Trigger = conversation.TriggerMention
		err := use.Execute(context.Background(), input, sink)
		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())

		mentioned := 4
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-group", RequestID: "req-3",
			Input: "再问一句", Trigger: conversation.TriggerFollowup, MentionSageID: &mentioned,
		}
		err = use.Execute(context.Background(), input, &eventRecorder{})
		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())

		Expect(repository.groupRoundCalls).To(BeZero())
		Expect(billing.charges).To(BeEmpty())
	})

	It("私聊不开放追问与点名", func() {
		repository.conversation = singleConversation()
		repository.conversationFound = true
		input.ConversationID = "conv-1"

		err := use.Execute(context.Background(), input, sink)
		Expect(errors.Is(err, app.ErrUnsupportedTrigger)).To(BeTrue())

		mentioned := 3
		input.Trigger = conversation.TriggerMention
		input.MentionSageID = &mentioned
		err = use.Execute(context.Background(), input, sink)
		Expect(errors.Is(err, app.ErrUnsupportedTrigger)).To(BeTrue())
		Expect(sink.acks).To(BeEmpty())
	})

	It("本轮还在生成中时，追问按轮次冲突拒绝", func() {
		repository.generating = true

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrRoundInProgress)).To(BeTrue())
		Expect(sink.acks).To(BeEmpty())
		Expect(generator.requests).To(BeEmpty())
	})

	It("还没定过阵容时不能追问，也不重新选人", func() {
		repository.conversation.Seats = nil

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
		Expect(matcher.calls).To(BeEmpty())
		Expect(sink.acks).To(BeEmpty())
		Expect(repository.groupRoundCalls).To(BeZero())
	})
})
