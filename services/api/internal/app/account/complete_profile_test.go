package account_test

import (
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	accountapp "lunyu/internal/app/account"
	"lunyu/internal/domain/account"
)

var _ = Describe("写资料", func() {
	It("昵称与标记合法时写入并标记完成", func(ctx SpecContext) {
		repository := newFakeRepository()

		item, err := completeProfile(repository).Execute(ctx, accountapp.CompleteProfileInput{
			AccountRef: "ref-1", Nick: "  阿鱼 ", AvatarMark: "灯",
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(repository.lastNick).To(Equal("阿鱼"))
		Expect(repository.lastMark).To(Equal("灯"))
		Expect(repository.lastAt).To(Equal(testNow))
		Expect(repository.lastAccountID).To(Equal("acc-1"))
		Expect(item.ProfileCompleted()).To(BeTrue())
	})

	It("昵称为空时不落库也不开户", func(ctx SpecContext) {
		repository := newFakeRepository()

		_, err := completeProfile(repository).Execute(ctx, accountapp.CompleteProfileInput{
			AccountRef: "ref-1", Nick: "   ", AvatarMark: "鱼",
		})

		Expect(errors.Is(err, account.ErrNickEmpty)).To(BeTrue())
		Expect(repository.provisionCalls).To(BeZero())
		Expect(repository.updateCalls).To(BeZero())
	})

	It("昵称超过十二字时拒绝", func(ctx SpecContext) {
		repository := newFakeRepository()

		_, err := completeProfile(repository).Execute(ctx, accountapp.CompleteProfileInput{
			AccountRef: "ref-1", Nick: "一二三四五六七八九十十一十二", AvatarMark: "鱼",
		})

		Expect(errors.Is(err, account.ErrNickTooLong)).To(BeTrue())
		Expect(repository.updateCalls).To(BeZero())
	})

	It("标记不在六值之内时拒绝", func(ctx SpecContext) {
		repository := newFakeRepository()

		_, err := completeProfile(repository).Execute(ctx, accountapp.CompleteProfileInput{
			AccountRef: "ref-1", Nick: "阿鱼", AvatarMark: "星",
		})

		Expect(errors.Is(err, account.ErrAvatarMarkInvalid)).To(BeTrue())
		Expect(repository.updateCalls).To(BeZero())
	})
})
