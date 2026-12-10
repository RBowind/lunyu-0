package wallet_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/wallet"
)

var _ = Describe("首字计一条", func() {
	var (
		repository *fakeRepository
		use        *app.ChargeAnswer
	)

	BeforeEach(func() {
		repository = &fakeRepository{result: app.ChargeResult{Status: app.ChargeApplied, BalanceFish: 9_960}}
		use = app.NewChargeAnswer(repository)
	})

	It("按账号、轮与应答标识写一条流水", func() {
		result, err := use.Execute(context.Background(), "dev:acc-1", "round-1", "message-1", testNow)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(app.ChargeApplied))
		Expect(result.BalanceFish).To(Equal(int64(9_960)))
		Expect(repository.charges).To(Equal([]chargeCall{{
			accountRef: "dev:acc-1", roundID: "round-1", messageID: "message-1", at: testNow,
		}}))
	})

	It("余额不足时原样带出仓储的结论", func() {
		repository.result = app.ChargeResult{Status: app.ChargeInsufficient, BalanceFish: 20}

		result, err := use.Execute(context.Background(), "dev:acc-1", "round-1", "message-1", testNow)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(app.ChargeInsufficient))
		Expect(result.BalanceFish).To(Equal(int64(20)))
	})

	It("同一应答重复请求由仓储判为已计过费", func() {
		repository.result = app.ChargeResult{Status: app.ChargeRepeated, BalanceFish: 9_960}

		result, err := use.Execute(context.Background(), "dev:acc-1", "round-1", "message-1", testNow)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(app.ChargeRepeated))
	})

	It("账号、轮或应答标识为空时拒绝且不写流水", func() {
		cases := []struct {
			name      string
			account   string
			roundID   string
			messageID string
		}{
			{name: "账号为空", account: "", roundID: "round-1", messageID: "message-1"},
			{name: "轮为空", account: "dev:acc-1", roundID: "", messageID: "message-1"},
			{name: "应答为空", account: "dev:acc-1", roundID: "round-1", messageID: ""},
		}
		for _, testCase := range cases {
			_, err := use.Execute(context.Background(), testCase.account, testCase.roundID, testCase.messageID, testNow)
			Expect(errors.Is(err, app.ErrInvalidCharge)).To(BeTrue(), testCase.name)
		}
		Expect(repository.charges).To(BeEmpty())
	})
})
