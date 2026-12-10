package account_test

import (
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	accountapp "lunyu/internal/app/account"
)

var _ = Describe("登录取账号", func() {
	It("按账号标识取回账号与余额", func(ctx SpecContext) {
		repository := newFakeRepository()

		result, err := ensureAccount(repository).Execute(ctx, "ref-1")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Account.Ref).To(Equal("ref-1"))
		Expect(result.BalanceFish).To(Equal(int64(10_000)))
		Expect(repository.provisionCalls).To(Equal(1))
		Expect(repository.lastRef).To(Equal("ref-1"))
	})

	It("没带账号标识时不受理", func(ctx SpecContext) {
		repository := newFakeRepository()

		_, err := ensureAccount(repository).Execute(ctx, "")

		Expect(errors.Is(err, accountapp.ErrInvalidAccountRef)).To(BeTrue())
		Expect(repository.provisionCalls).To(BeZero())
	})

	It("仓储出错时原样上报", func(ctx SpecContext) {
		repository := newFakeRepository()
		repository.err = errors.New("db down")

		_, err := ensureAccount(repository).Execute(ctx, "ref-1")

		Expect(err).To(MatchError("db down"))
	})
})
