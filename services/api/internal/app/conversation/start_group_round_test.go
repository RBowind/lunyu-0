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

var _ = Describe("开一轮群聊", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		generator  *fakeGenerator
		matcher    *fakeMatcher
		profiles   *fakeProfiles
		billing    *fakeBilling
		quota      *fakeGuestQuota
		sink       *eventRecorder
		use        *app.StartRound
		input      app.StartRoundInput
	)

	online := councilProfiles()

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = groupConversation()
		repository.conversationFound = true
		byID := map[int]app.SageProfile{}
		for _, profile := range online {
			byID[profile.ID] = profile
		}
		sages = &fakeSages{profiles: online, byID: byID}
		generator = &fakeGenerator{chunks: []app.Delta{{Text: "答"}}}
		matcher = &fakeMatcher{ids: councilSeatIDs()}
		profiles = &fakeProfiles{completed: true}
		billing = newFakeBilling()
		quota = &fakeGuestQuota{}
		sink = &eventRecorder{}
		use = app.NewStartRound(
			repository, sages, profiles, billing, generator, matcher, fakeClock{now: testNow},
			app.NewGuestRoundQuota(quota, fakeClock{now: testNow}),
			app.StreamConfig{},
		)
		input = app.StartRoundInput{
			Owner:          conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"},
			ConversationID: "conv-group", RequestID: "req-1",
			Input: "一个人怎样才算真的把一件事想清楚了？", Trigger: conversation.TriggerQuestion,
		}
	})

	It("按话题一次选人，先发阵容再按座位顺序逐位应答", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(matcher.calls).To(HaveLen(1))
		Expect(matcher.calls[0].Topic).To(Equal(input.Input))
		Expect(matcher.calls[0].Candidates).To(HaveLen(len(online)))
		Expect(matcher.calls[0].Candidates[0].Thoughts).NotTo(BeEmpty())

		Expect(sink.seats).To(HaveLen(1))
		seats := sink.seats[0]
		Expect(seats).To(HaveLen(conversation.CouncilSeats))
		Expect(seatSageIDs(seats)).To(Equal(councilSeatIDs()))
		Expect(seatNumbers(seats)).To(Equal([]int{1, 2, 3, 4, 5, 6, 7, 8}))

		Expect(sink.sequence).To(Equal([]string{
			"ack", "seats",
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

		Expect(sink.seatStarts).To(HaveLen(conversation.CouncilSeats))
		Expect(sink.seatStarts[0].seat).To(Equal(1))
		Expect(sink.seatStarts[0].sageID).To(Equal(3))
		Expect(sink.seatStarts[1].sageID).To(Equal(4))
		Expect(sink.seatStarts[2].sageID).To(Equal(1))

		Expect(sink.deltas).To(HaveLen(conversation.CouncilSeats))
		Expect(generator.requests).To(HaveLen(conversation.CouncilSeats))
		Expect(generator.requests[0].Sage.Name).To(Equal("孔子"))
		Expect(generator.requests[1].Sage.Name).To(Equal("老子"))
		Expect(generator.requests[2].Sage.Name).To(Equal("苏格拉底"))
		Expect(generator.requests[0].Input).To(Equal(input.Input))
		Expect(generator.requests[0].GroupRules).To(Equal(app.GroupCouncilRules))

		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundSettled))
		Expect(sink.settled[0].chargedCount).To(Equal(conversation.CouncilSeats))
		Expect(sink.failures).To(BeEmpty())

		Expect(repository.groupRoundCalls).To(Equal(1))
		Expect(repository.createdGroupSeats[0]).To(Equal(councilSeatIDs()))
	})

	It("后一席的生成请求带上本轮前面各席已落定的正文", func() {
		generator.texts = []string{"仁者爱人。", "道可道，非常道。", "我唯一知道的是我一无所知。"}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(generator.requests).To(HaveLen(conversation.CouncilSeats))
		Expect(generator.requests[0].Earlier).To(BeEmpty())
		Expect(generator.requests[1].Earlier).To(Equal([]app.SeatSpeech{
			{Seat: 1, SageName: "孔子", Text: "仁者爱人。"},
		}))
		Expect(generator.requests[2].Earlier).To(Equal([]app.SeatSpeech{
			{Seat: 1, SageName: "孔子", Text: "仁者爱人。"},
			{Seat: 2, SageName: "老子", Text: "道可道，非常道。"},
		}))
		for _, request := range generator.requests {
			// Written 只放续写前缀，前席正文单列，两者不混用。
			Expect(request.Written).To(BeEmpty())
			Expect(request.Input).To(Equal(input.Input))
		}
		// 每位一条流水，各挂各的应答消息，轮末一次结清，条数等于座位数。
		Expect(billing.charges).To(HaveLen(conversation.CouncilSeats))
		seatMessageIDs := make([]string, 0, len(sink.seatStarts))
		for _, start := range sink.seatStarts {
			seatMessageIDs = append(seatMessageIDs, start.messageID)
		}
		for index, charge := range billing.charges {
			Expect(charge.messageID).To(Equal(seatMessageIDs[index]))
		}
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].chargedCount).To(Equal(conversation.CouncilSeats))
	})

	It("每位一席一条应答，座位号递增且应答人数等于阵容人数", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.groupReplies).To(HaveLen(1))
		replies := repository.groupReplies[0]
		Expect(replies).To(HaveLen(len(sink.seats[0])))
		Expect(replies).To(HaveLen(len(sink.seatStarts)))
		for index, reply := range replies {
			Expect(reply.Role).To(Equal(conversation.RoleSage))
			Expect(reply.SeatOrder).NotTo(BeNil())
			Expect(*reply.SeatOrder).To(Equal(index + 1))
			Expect(reply.SageID).NotTo(BeNil())
			Expect(*reply.SageID).To(Equal(sink.seats[0][index].SageID))
			Expect(repository.finalized[reply.ID]).To(Equal(conversation.MessageDone))
		}
	})

	It("匹配结果按在线名单回表过滤，下架与重复的标识被丢掉", func() {
		matcher.ids = []int{3, 99, 4, 3, 1}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		seats := sink.seats[0]
		Expect(seats).To(HaveLen(conversation.CouncilSeats))
		Expect(seatSageIDs(seats)).To(Equal(councilSeatIDs()))
	})

	It("候选海域不足八片时按匹配失败处理，该轮不落库也不发阵容", func() {
		sages.profiles = online[:7]

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrMatchEmpty)).To(BeTrue())
		Expect(repository.groupRoundCalls).To(BeZero())
		Expect(repository.createdGroupSeats).To(BeEmpty())
		Expect(sink.seats).To(BeEmpty())
		Expect(sink.acks).To(BeEmpty())
		Expect(generator.requests).To(BeEmpty())
	})

	It("选人覆盖超过八席时仍只保留八海各一位", func() {
		matcher.ids = append(councilSeatIDs(), 39)

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		seats := sink.seats[0]
		Expect(seats).To(HaveLen(conversation.CouncilSeats))
		Expect(seatSageIDs(seats)).To(Equal(councilSeatIDs()))
	})

	It("阵容定下后后续轮沿用同一阵容，不再选人", func() {
		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())
		Expect(repository.conversation.Seats).To(Equal(councilSeatIDs()))

		second := &eventRecorder{}
		input.RequestID = "req-2"
		input.Input = "换一个话题"
		Expect(use.Execute(context.Background(), input, second)).To(Succeed())

		Expect(matcher.calls).To(HaveLen(1))
		Expect(second.seats).To(HaveLen(1))
		Expect(seatSageIDs(second.seats[0])).To(Equal(councilSeatIDs()))
		Expect(second.seatStarts).To(HaveLen(conversation.CouncilSeats))
	})

	It("群聊里某一位中断时该条定稿为中断并暂停本轮，不结清", func() {
		generator.err = errors.New("dial failed")

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.settled).To(BeEmpty())
		Expect(sink.seatStarts).To(HaveLen(1))
		// 一位没走完，后面的座位一个都不生成。
		Expect(generator.requests).To(HaveLen(1))
		Expect(repository.finalized[repository.groupReplies[0][0].ID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(repository.createdRounds[0].ID))
		Expect(sink.paused).To(HaveLen(1))
		Expect(sink.paused[0].roundID).To(Equal(repository.createdRounds[0].ID))
		Expect(sink.paused[0].messageID).To(Equal(repository.groupReplies[0][0].ID))
	})

	It("游客开群聊一轮也只扣一次，与阵容人数无关", func() {
		guest := groupConversation()
		guest.OwnerType = conversation.OwnerGuest
		guest.OwnerKey = "device-1"
		repository.conversation = guest
		input.Owner = conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"}
		input.GuestIP = netip.MustParseAddr("203.0.113.9")
		matcher.ids = []int{3, 4, 1, 6, 15}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(quota.calls).To(HaveLen(1))
		Expect(quota.calls[0].deviceID).To(Equal("device-1"))
		Expect(quota.calls[0].ip).To(Equal(netip.MustParseAddr("203.0.113.9")))
		Expect(quota.calls[0].now).To(Equal(testNow))
		Expect(repository.createdGroupSeats[0]).To(HaveLen(conversation.CouncilSeats))
	})

	It("资料没填完时不选人、不落库、不扣次数", func() {
		profiles.completed = false

		err := use.Execute(context.Background(), input, sink)

		Expect(errors.Is(err, app.ErrProfileIncomplete)).To(BeTrue())
		Expect(matcher.calls).To(BeEmpty())
		Expect(quota.calls).To(BeEmpty())
		Expect(repository.groupRoundCalls).To(BeZero())
		Expect(sink.acks).To(BeEmpty())
	})

	It("中断时把已计费条数写进暂停轮", func() {
		generator.chunks = []app.Delta{{Text: "答"}, {Err: errors.New("upstream cut")}}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.paused).To(HaveLen(1))
		Expect(repository.pausedCharged).To(Equal([]int{1}))
		roundID := repository.createdRounds[0].ID
		Expect(repository.roundStates[roundID].ChargedCount).To(Equal(1))
	})

	It("另起话题前把暂停轮提前终止，已写内容保留", func() {
		repository.roundStates["round-old"] = conversation.Round{
			ID: "round-old", ConversationID: "conv-group", Seq: 1, RequestID: "req-old",
			Trigger: conversation.TriggerQuestion, UserInput: "上一问",
			Status: conversation.RoundPaused, ChargedCount: 1,
			CreatedAt: testNow, UpdatedAt: testNow,
		}
		sageID := 4
		seat := 2
		repository.storedMessages["old-reply"] = conversation.Message{
			ID: "old-reply", ConversationID: "conv-group", RoundID: "round-old", Seq: 2,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Content: "旧的话", Status: conversation.MessageCut, CreatedAt: testNow,
		}
		repository.storedMessages["old-thinking"] = conversation.Message{
			ID: "old-thinking", ConversationID: "conv-group", RoundID: "round-old", Seq: 3,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Status: conversation.MessageThinking, CreatedAt: testNow,
		}

		Expect(use.Execute(context.Background(), input, sink)).To(Succeed())

		Expect(repository.halted).To(Equal([]string{"round-old"}))
		Expect(repository.roundStates["round-old"].Status).To(Equal(conversation.RoundHalted))
		Expect(repository.storedMessages["old-reply"].Content).To(Equal("旧的话"))
		Expect(repository.storedMessages["old-reply"].Status).To(Equal(conversation.MessageCut))
		Expect(repository.storedMessages["old-thinking"].Status).To(Equal(conversation.MessageCut))
		Expect(repository.groupRoundCalls).To(Equal(1))
		Expect(sink.acks).To(HaveLen(1))
	})
})
