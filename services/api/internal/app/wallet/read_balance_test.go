package wallet_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/wallet"
)

var _ = Describe("读余额", func() {
	var (
		repository *fakeRepository
		use        *app.ReadBalance
	)

	BeforeEach(func() {
		repository = &fakeRepository{balance: 9_960}
		use = app.NewReadBalance(repository)
	})

	It("返回账号当前余额", func() {
		balance, err := use.Execute(context.Background(), "dev:acc-1")

		Expect(err).NotTo(HaveOccurred())
		Expect(balance).To(Equal(int64(9_960)))
		Expect(repository.balanceCalls).To(Equal([]string{"dev:acc-1"}))
	})

	It("账号标识为空时拒绝且不读仓储", func() {
		_, err := use.Execute(context.Background(), "  ")

		Expect(errors.Is(err, app.ErrInvalidAccountRef)).To(BeTrue())
		Expect(repository.balanceCalls).To(BeEmpty())
	})

	It("仓储读不到时把错误上浮", func() {
		repository.balanceErr = errors.New("db down")

		_, err := use.Execute(context.Background(), "dev:acc-1")

		Expect(err).To(MatchError("db down"))
	})
})
