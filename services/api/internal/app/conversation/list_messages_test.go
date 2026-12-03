package conversation_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

func makeMessages(count int, startSeq int) []conversation.Message {
	items := make([]conversation.Message, 0, count)
	for index := 0; index < count; index++ {
		items = append(items, conversation.Message{
			ID: "message-" + string(rune('a'+index)), Seq: startSeq - index,
			Role: conversation.RoleSage, Status: conversation.MessageDone,
		})
	}
	return items
}

var _ = Describe("历史分页", func() {
	var (
		repository *fakeRepository
		use        *app.ListMessages
		owner      conversation.Owner
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		repository.conversation = singleConversation()
		repository.conversationFound = true
		use = app.NewListMessages(repository)
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
	})

	It("返回最近一页、最旧序号与是否还有更早", func() {
		repository.listMessages = makeMessages(31, 61)

		page, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(page.Items).To(HaveLen(30))
		Expect(page.Items[0].Seq).To(Equal(61))
		Expect(page.Items[29].Seq).To(Equal(32))
		Expect(page.NextBefore).NotTo(BeNil())
		Expect(*page.NextBefore).To(Equal(32))
		Expect(page.HasMore).To(BeTrue())
		Expect(repository.listCalls[0].limit).To(Equal(31))
		Expect(repository.listCalls[0].before).To(BeNil())
	})

	It("没有更早消息时 hasMore 为假但仍给最旧序号", func() {
		repository.listMessages = makeMessages(4, 10)

		page, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1", Limit: 30,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(page.Items).To(HaveLen(4))
		Expect(page.HasMore).To(BeFalse())
		Expect(page.NextBefore).NotTo(BeNil())
		Expect(*page.NextBefore).To(Equal(7))
	})

	It("把 before 原样传给仓储", func() {
		before := 59

		_, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1", Before: &before,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.listCalls[0].before).To(Equal(&before))
	})

	It("limit 超过上限时按无效输入拒绝", func() {
		_, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1", Limit: 101,
		})

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
		Expect(repository.listCalls).To(BeEmpty())
	})

	It("limit 为负数时按无效输入拒绝", func() {
		_, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1", Limit: -1,
		})

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
		Expect(repository.listCalls).To(BeEmpty())
	})

	It("空会话返回空数组而不是 nil", func() {
		page, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-1",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(page.Items).NotTo(BeNil())
		Expect(page.Items).To(BeEmpty())
		Expect(page.NextBefore).To(BeNil())
		Expect(page.HasMore).To(BeFalse())
	})

	It("会话不属于当前归属方时按不存在处理", func() {
		_, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner:          conversation.Owner{Type: conversation.OwnerGuest, Key: "device-1"},
			ConversationID: "conv-1",
		})

		Expect(errors.Is(err, app.ErrConversationNotFound)).To(BeTrue())
		Expect(repository.listCalls).To(BeEmpty())
	})

	It("会话不存在时按不存在处理", func() {
		repository.conversationFound = false

		_, err := use.Execute(context.Background(), app.ListMessagesInput{
			Owner: owner, ConversationID: "conv-missing",
		})

		Expect(errors.Is(err, app.ErrConversationNotFound)).To(BeTrue())
	})
})
