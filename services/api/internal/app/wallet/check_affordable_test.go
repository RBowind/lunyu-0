package wallet_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/wallet"
)

var _ = Describe("判够不够开一轮", func() {
	var (
		repository *fakeRepository
		use        *app.CheckAffordable
	)

	BeforeEach(func() {
		repository = &fakeRepository{balance: 40}
		use = app.NewCheckAffordable(repository)
	})

	It("余额刚好够一条时放行", func() {
		affordable, err := use.Execute(context.Background(), "dev:acc-1")

		Expect(err).NotTo(HaveOccurred())
		Expect(affordable).To(BeTrue())
	})

	It("余额差一鱼元时判为不够", func() {
		repository.balance = 39

		affordable, err := use.Execute(context.Background(), "dev:acc-1")

		Expect(err).NotTo(HaveOccurred())
		Expect(affordable).To(BeFalse())
	})

	It("账号标识为空时拒绝且不读仓储", func() {
		_, err := use.Execute(context.Background(), "")

		Expect(errors.Is(err, app.ErrInvalidAccountRef)).To(BeTrue())
		Expect(repository.balanceCalls).To(BeEmpty())
	})
})
