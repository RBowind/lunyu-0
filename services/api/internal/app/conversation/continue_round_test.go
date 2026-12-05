package conversation_test

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var _ = Describe("续写暂停的轮", func() {
	const (
		roundID = "round-1"
		replyID = "reply-1"
	)

	var (
		repository *fakeRepository
		sages      *fakeSages
		billing    *fakeBilling
		generator  *fakeGenerator
		sink       *eventRecorder
		use        *app.ContinueRound
		owner      conversation.Owner
	)

	seedPaused := func(content string) {
		sageID := 3
		seat := 1
		at := testNow
		repository.roundStates[roundID] = conversation.Round{
			ID: roundID, ConversationID: "conv-1", Seq: 1, RequestID: "req-1",
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundPaused, ChargedCount: 1,
			CreatedAt: testNow, UpdatedAt: testNow,
		}
		repository.storedMessages[replyID] = conversation.Message{
			ID: replyID, ConversationID: "conv-1", RoundID: roundID, Seq: 2,
			Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
			Content: content, Status: conversation.MessageCut, FirstTextAt: &at, CreatedAt: testNow,
		}
	}

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = singleConversation()
		repository.conversationFound = true
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子", Persona: "你是孔子。"}}
		generator = &fakeGenerator{}
		sink = &eventRecorder{}
		billing = newFakeBilling()
		use = app.NewContinueRound(repository, sages, billing, generator, fakeClock{now: testNow}, app.StreamConfig{})
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
		seedPaused("你")
	})

	It("从已保存正文之后续写，拼起来与一次生成逐字相同", func() {
		generator.chunks = []app.Delta{{Text: "问的是"}, {Text: "什么"}}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(generator.requests).To(HaveLen(1))
		Expect(generator.requests[0].Input).To(Equal("一个人怎样才算想清楚？"))
		Expect(generator.requests[0].Written).To(Equal("你"))
		Expect(repository.storedMessages[replyID].Content).To(Equal("你问的是什么"))
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageDone))
		Expect(repository.settled).NotTo(BeNil())
		Expect(repository.settled.roundID).To(Equal(roundID))
		Expect(repository.settled.status).To(Equal(conversation.RoundSettled))
		Expect(repository.settled.chargedCount).To(Equal(1))
		Expect(repository.resumed).To(HaveLen(1))
		Expect(repository.resumed[0].messageID).To(Equal(replyID))

		Expect(sink.seatStart).To(Equal([]seatStartCall{{messageID: replyID, seat: 1, sageID: 3}}))
		Expect(sink.deltas).To(Equal([]string{"问的是", "什么"}))
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageDone))
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundSettled))
	})

	It("不新增应答行、不新增使用者消息，且不改写首字时间", func() {
		generator.chunks = []app.Delta{{Text: "问的是"}}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(repository.createRoundCalls).To(BeZero())
		Expect(repository.createdReplies).To(BeEmpty())
		Expect(repository.createdUsers).To(BeEmpty())
		Expect(repository.speaking).NotTo(HaveKey(replyID))
		Expect(repository.storedMessages[replyID].FirstTextAt).NotTo(BeNil())
		Expect(*repository.storedMessages[replyID].FirstTextAt).To(Equal(testNow))
	})

	It("再次断流时该条仍为中断、轮仍暂停，不发结清", func() {
		generator.chunks = []app.Delta{{Text: "问"}, {Err: errors.New("upstream cut")}}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(repository.storedMessages[replyID].Content).To(Equal("你问"))
		Expect(repository.finalized[replyID]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(roundID))
		Expect(repository.settled).To(BeNil())
		Expect(sink.deltas).To(Equal([]string{"问"}))
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.settled).To(BeEmpty())
		Expect(sink.paused).To(HaveLen(1))
		Expect(sink.paused[0].roundID).To(Equal(roundID))
		Expect(sink.paused[0].messageID).To(Equal(replyID))
	})

	It("就这样吧把该位保持中断并结清本轮，不再生成", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(generator.requests).To(BeEmpty())
		Expect(repository.storedMessages[replyID].Status).To(Equal(conversation.MessageCut))
		Expect(repository.finalized).To(BeEmpty())
		Expect(repository.settled).NotTo(BeNil())
		Expect(repository.settled.status).To(Equal(conversation.RoundSettled))
		Expect(repository.settled.chargedCount).To(Equal(1))
		Expect(sink.seatDone).To(BeEmpty())
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundSettled))
	})

	It("轮不是暂停状态时拒绝", func() {
		item := repository.roundStates[roundID]
		item.Status = conversation.RoundSettled
		repository.roundStates[roundID] = item

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(errors.Is(err, app.ErrRoundNotPaused)).To(BeTrue())
		Expect(generator.requests).To(BeEmpty())
	})

	It("应答不属于该轮时拒绝", func() {
		other := repository.storedMessages[replyID]
		other.RoundID = "round-other"
		repository.storedMessages[replyID] = other

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(errors.Is(err, app.ErrMessageNotFound)).To(BeTrue())
		Expect(generator.requests).To(BeEmpty())
	})

	It("应答已经定稿时拒绝续写", func() {
		item := repository.storedMessages[replyID]
		item.Status = conversation.MessageDone
		repository.storedMessages[replyID] = item

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: replyID,
		}, sink)

		Expect(errors.Is(err, app.ErrMessageNotFound)).To(BeTrue())
	})

	It("retry 缺少应答标识时按无效请求拒绝", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry,
		}, sink)

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
	})

	It("只接受 retry 与 next 两个动作", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: "pause",
		}, sink)

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
	})

	It("归属方不符时按会话不存在处理", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner:   conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:other"},
			RoundID: roundID, Action: app.ContinueNext,
		}, sink)

		Expect(errors.Is(err, app.ErrConversationNotFound)).To(BeTrue())
	})

	It("轮不存在时按不是暂停状态处理", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: "round-missing", Action: app.ContinueNext,
		}, sink)

		Expect(errors.Is(err, app.ErrRoundNotPaused)).To(BeTrue())
	})
})

var _ = Describe("续写暂停的群聊轮", func() {
	const (
		roundID   = "round-group"
		seatOne   = "reply-1"
		seatTwo   = "reply-2"
		seatThree = "reply-3"
	)

	var (
		repository *fakeRepository
		sages      *fakeSages
		billing    *fakeBilling
		generator  *fakeGenerator
		sink       *eventRecorder
		use        *app.ContinueRound
		owner      conversation.Owner
	)

	seedPausedGroup := func() {
		repository.conversation = groupConversation()
		repository.conversation.Seats = councilSeatIDs()
		repository.conversationFound = true
		repository.roundStates[roundID] = conversation.Round{
			ID: roundID, ConversationID: "conv-group", Seq: 1, RequestID: "req-group",
			Trigger: conversation.TriggerQuestion, UserInput: "一个人怎样才算想清楚？",
			Status: conversation.RoundPaused, ChargedCount: 1,
			CreatedAt: testNow, UpdatedAt: testNow,
		}
		at := testNow
		for index, item := range []struct {
			id      string
			sageID  int
			seat    int
			content string
			status  conversation.MessageStatus
			first   *time.Time
		}{
			{seatOne, 3, 1, "仁者爱人。", conversation.MessageDone, &at},
			{seatTwo, 4, 2, "道可", conversation.MessageCut, &at},
			{seatThree, 1, 3, "", conversation.MessageThinking, nil},
		} {
			sageID := item.sageID
			seat := item.seat
			repository.storedMessages[item.id] = conversation.Message{
				ID: item.id, ConversationID: "conv-group", RoundID: roundID, Seq: index + 2,
				Role: conversation.RoleSage, SageID: &sageID, SeatOrder: &seat,
				Content: item.content, Status: item.status, FirstTextAt: item.first, CreatedAt: testNow,
			}
		}
	}

	BeforeEach(func() {
		repository = newFakeRepository()
		seedPausedGroup()
		sages = &fakeSages{byID: map[int]app.SageProfile{
			3: {ID: 3, Name: "孔子", Persona: "你是孔子。"},
			4: {ID: 4, Name: "老子", Persona: "你是老子。"},
			1: {ID: 1, Name: "苏格拉底", Persona: "你是苏格拉底。"},
		}}
		generator = &fakeGenerator{}
		sink = &eventRecorder{}
		billing = newFakeBilling()
		use = app.NewContinueRound(repository, sages, billing, generator, fakeClock{now: testNow}, app.StreamConfig{})
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
	})

	It("重试从已保存正文续写同一条，再按座位顺序跑完余下座位", func() {
		generator.texts = []string{"道，非常道。", "我唯一知道的是我一无所知。"}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: seatTwo,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(generator.requests).To(HaveLen(2))
		Expect(generator.requests[0].Sage.Name).To(Equal("老子"))
		Expect(generator.requests[0].Input).To(Equal("一个人怎样才算想清楚？"))
		Expect(generator.requests[0].Written).To(Equal("道可"))
		Expect(generator.requests[0].Earlier).To(Equal([]app.SeatSpeech{
			{Seat: 1, SageName: "孔子", Text: "仁者爱人。"},
		}))
		Expect(generator.requests[1].Sage.Name).To(Equal("苏格拉底"))
		Expect(generator.requests[1].Written).To(BeEmpty())
		Expect(generator.requests[1].Earlier).To(Equal([]app.SeatSpeech{
			{Seat: 1, SageName: "孔子", Text: "仁者爱人。"},
			{Seat: 2, SageName: "老子", Text: "道可道，非常道。"},
		}))

		// 续写接在同一条上，不新增消息；余下座位各用原占位行。
		Expect(repository.createRoundCalls).To(BeZero())
		Expect(repository.createdReplies).To(BeEmpty())
		Expect(repository.storedMessages[seatTwo].Content).To(Equal("道可道，非常道。"))
		Expect(repository.finalized[seatTwo]).To(Equal(conversation.MessageDone))
		Expect(repository.storedMessages[seatThree].Content).To(Equal("我唯一知道的是我一无所知。"))
		Expect(repository.finalized[seatThree]).To(Equal(conversation.MessageDone))
		Expect(repository.resumed).To(HaveLen(1))
		Expect(repository.resumed[0].roundID).To(Equal(roundID))
		Expect(repository.resumed[0].messageID).To(Equal(seatTwo))

		// 续写不重复计费，只有余下一席在首字时计 40；本轮记两条。
		Expect(billing.charges).To(HaveLen(1))
		Expect(billing.charges[0].messageID).To(Equal(seatThree))
		Expect(repository.settled).NotTo(BeNil())
		Expect(repository.settled.roundID).To(Equal(roundID))
		Expect(repository.settled.status).To(Equal(conversation.RoundSettled))
		Expect(repository.settled.chargedCount).To(Equal(2))
		Expect(repository.roundStates[roundID].Status).To(Equal(conversation.RoundSettled))

		Expect(sink.seatStart).To(Equal([]seatStartCall{
			{messageID: seatTwo, seat: 2, sageID: 4},
			{messageID: seatThree, seat: 3, sageID: 1},
		}))
		Expect(sink.seatDone).To(HaveLen(2))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageDone))
		Expect(sink.seatDone[1].status).To(Equal(conversation.MessageDone))
		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].status).To(Equal(conversation.RoundSettled))
		Expect(sink.settled[0].chargedCount).To(Equal(2))
		Expect(sink.failures).To(BeEmpty())
	})

	It("让下一位接着跳过中断的座位，只跑余下座位", func() {
		generator.texts = []string{"我唯一知道的是我一无所知。"}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(generator.requests).To(HaveLen(1))
		Expect(generator.requests[0].Sage.Name).To(Equal("苏格拉底"))
		// 中断的一位没说完，不进前序正文。
		Expect(generator.requests[0].Earlier).To(Equal([]app.SeatSpeech{
			{Seat: 1, SageName: "孔子", Text: "仁者爱人。"},
		}))
		Expect(repository.storedMessages[seatTwo].Status).To(Equal(conversation.MessageCut))
		Expect(repository.storedMessages[seatTwo].Content).To(Equal("道可"))
		Expect(repository.reopened).To(Equal([]string{roundID}))
		Expect(repository.resumed).To(BeEmpty())
		Expect(repository.settled.chargedCount).To(Equal(2))
		Expect(sink.seatStart).To(Equal([]seatStartCall{{messageID: seatThree, seat: 3, sageID: 1}}))
		Expect(sink.settled).To(HaveLen(1))
	})

	It("两个出口都恢复同一轮，轮标识不变", func() {
		generator.texts = []string{"道，非常道。", "我唯一知道的是我一无所知。"}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: seatTwo,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(sink.settled).To(HaveLen(1))
		Expect(sink.settled[0].roundID).To(Equal(roundID))
		Expect(repository.settled.roundID).To(Equal(roundID))
		Expect(repository.roundStates[roundID].ID).To(Equal(roundID))
	})

	It("续写再次断流时该条仍为中断、轮仍暂停，余下座位不生成", func() {
		generator.chunks = []app.Delta{{Text: "问"}, {Err: errors.New("upstream cut")}}

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: seatTwo,
		}, sink)
		Expect(err).NotTo(HaveOccurred())

		Expect(repository.storedMessages[seatTwo].Content).To(Equal("道可问"))
		Expect(repository.finalized[seatTwo]).To(Equal(conversation.MessageCut))
		Expect(repository.paused).To(ContainElement(roundID))
		Expect(repository.pausedCharged[len(repository.pausedCharged)-1]).To(Equal(1))
		Expect(repository.settled).To(BeNil())
		Expect(generator.requests).To(HaveLen(1))
		Expect(sink.seatDone).To(HaveLen(1))
		Expect(sink.seatDone[0].status).To(Equal(conversation.MessageCut))
		Expect(sink.settled).To(BeEmpty())
		Expect(sink.failures).To(HaveLen(1))
		Expect(sink.paused).To(HaveLen(1))
		Expect(sink.paused[0].roundID).To(Equal(roundID))
		Expect(sink.paused[0].messageID).To(Equal(seatTwo))
	})

	It("重试带的应答不属于本轮时拒绝", func() {
		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueRetry, MessageID: seatOne,
		}, sink)

		Expect(errors.Is(err, app.ErrMessageNotFound)).To(BeTrue())
		Expect(repository.resumed).To(BeEmpty())
		Expect(generator.requests).To(BeEmpty())
	})
})
