package conversation_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/conversation"
	"lunyu/internal/domain/conversation"
)

var _ = Describe("建会话或取回私聊", func() {
	var (
		repository *fakeRepository
		sages      *fakeSages
		use        *app.OpenConversation
		owner      conversation.Owner
	)

	BeforeEach(func() {
		repository = newFakeRepository()
		sages = &fakeSages{profile: app.SageProfile{ID: 3, Name: "孔子"}}
		use = app.NewOpenConversation(repository, sages, fakeClock{now: testNow})
		owner = conversation.Owner{Type: conversation.OwnerAccount, Key: "dev:demo"}
	})

	It("已有会话时返回最近一条且不新建", func() {
		sageID := 3
		existing := conversation.Conversation{ID: "conv-old", Kind: conversation.KindSingle, SageID: &sageID}
		repository.latest = existing
		repository.latestFound = true

		result, err := use.Execute(context.Background(), owner, conversation.KindSingle, &sageID)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Conversation.ID).To(Equal("conv-old"))
		Expect(result.Created).To(BeFalse())
		Expect(repository.createdConvs).To(BeEmpty())
	})

	It("没有会话时按归属方与智者新建", func() {
		sageID := 3

		result, err := use.Execute(context.Background(), owner, conversation.KindSingle, &sageID)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Created).To(BeTrue())
		Expect(result.Conversation.ID).NotTo(BeEmpty())
		Expect(result.Conversation.Kind).To(Equal(conversation.KindSingle))
		Expect(result.Conversation.OwnerType).To(Equal(conversation.OwnerAccount))
		Expect(result.Conversation.OwnerKey).To(Equal("dev:demo"))
		Expect(result.Conversation.SageID).To(Equal(&sageID))
		Expect(result.Conversation.CreatedAt).To(Equal(testNow))
		Expect(repository.createdConvs).To(HaveLen(1))
	})

	It("智者不存在或下架时返回下架错误且不落库", func() {
		sageID := 99
		sages.err = app.ErrSageOffline

		_, err := use.Execute(context.Background(), owner, conversation.KindSingle, &sageID)

		Expect(errors.Is(err, app.ErrSageOffline)).To(BeTrue())
		Expect(repository.createdConvs).To(BeEmpty())
	})

	It("缺私聊对象时返回输入错误", func() {
		_, err := use.Execute(context.Background(), owner, conversation.KindSingle, nil)

		Expect(errors.Is(err, app.ErrInvalidInput)).To(BeTrue())
	})

	It("群聊每次新建且不查智者", func() {
		result, err := use.Execute(context.Background(), owner, conversation.KindGroup, nil)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Created).To(BeTrue())
		Expect(result.Conversation.Kind).To(Equal(conversation.KindGroup))
		Expect(result.Conversation.SageID).To(BeNil())
		Expect(sages.calls).To(BeEmpty())
	})
})
