package conversation_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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
		use = app.NewContinueRound(repository, sages, billing, generator, fakeClock{now: testNow})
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

	It("群聊续轮暂不支持", func() {
		group := singleConversation()
		group.Kind = conversation.KindGroup
		repository.conversation = group

		err := use.Execute(context.Background(), app.ContinueRoundInput{
			Owner: owner, RoundID: roundID, Action: app.ContinueNext,
		}, sink)

		Expect(errors.Is(err, app.ErrUnsupportedKind)).To(BeTrue())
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
