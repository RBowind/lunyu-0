package wallet_test

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/wallet"
	"lunyu/internal/domain/code"
)

type redeemCall struct {
	accountID string
	code      string
	at        time.Time
}

type fakeRedeemRepository struct {
	calls  []redeemCall
	result app.RedeemResult
	err    error
}

func (f *fakeRedeemRepository) Redeem(
	_ context.Context, accountID, normalized string, at time.Time,
) (app.RedeemResult, error) {
	f.calls = append(f.calls, redeemCall{accountID: accountID, code: normalized, at: at})
	if f.err != nil {
		return app.RedeemResult{}, f.err
	}
	return f.result, nil
}

type fakeEnsurer struct {
	calls     []string
	accountID string
	err       error
}

func (f *fakeEnsurer) Ensure(_ context.Context, accountRef string) (string, error) {
	f.calls = append(f.calls, accountRef)
	if f.err != nil {
		return "", f.err
	}
	return f.accountID, nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

var _ = Describe("兑换补额码", func() {
	var (
		repository *fakeRedeemRepository
		ensurer    *fakeEnsurer
		use        *app.RedeemCode
	)

	BeforeEach(func() {
		repository = &fakeRedeemRepository{result: app.RedeemResult{
			AmountFish: 50_000, BalanceFish: 59_960, Kind: code.KindInvite,
		}}
		ensurer = &fakeEnsurer{accountID: "account-1"}
		use = app.NewRedeemCode(repository, ensurer, fixedClock{now: testNow})
	})

	It("规范化码面后按账号标识兑换，带回金额、余额与码种", func() {
		result, err := use.Execute(context.Background(), "dev:acc-1", "  invite-abc  ")

		Expect(err).NotTo(HaveOccurred())
		Expect(result.AmountFish).To(Equal(int64(50_000)))
		Expect(result.BalanceFish).To(Equal(int64(59_960)))
		Expect(result.Kind).To(Equal(code.KindInvite))
		Expect(ensurer.calls).To(Equal([]string{"dev:acc-1"}))
		Expect(repository.calls).To(Equal([]redeemCall{{
			accountID: "account-1", code: "INVITE-ABC", at: testNow,
		}}))
	})

	It("账号标识为空时拒绝，不查询也不写流水", func() {
		for _, accountRef := range []string{"", "   "} {
			_, err := use.Execute(context.Background(), accountRef, "INVITE-ABC")
			Expect(errors.Is(err, app.ErrInvalidAccountRef)).To(BeTrue())
		}
		Expect(ensurer.calls).To(BeEmpty())
		Expect(repository.calls).To(BeEmpty())
	})

	It("码面为空或含空格时按码无效拒绝，不查询也不写流水", func() {
		cases := []string{"", "   ", "AB CD"}
		for _, raw := range cases {
			_, err := use.Execute(context.Background(), "dev:acc-1", raw)
			Expect(errors.Is(err, code.ErrInvalidCode)).To(BeTrue(), raw)
		}
		Expect(ensurer.calls).To(BeEmpty())
		Expect(repository.calls).To(BeEmpty())
	})

	It("仓储判为作废或已用过时原样带回错误", func() {
		for _, sentinel := range []error{app.ErrCodeInvalid, app.ErrCodeUsed} {
			repository.err = sentinel

			_, err := use.Execute(context.Background(), "dev:acc-1", "invite-abc")

			Expect(errors.Is(err, sentinel)).To(BeTrue())
		}
	})

	It("取账号失败时不进入兑换事务", func() {
		ensurer.err = errors.New("db down")

		_, err := use.Execute(context.Background(), "dev:acc-1", "invite-abc")

		Expect(err).To(HaveOccurred())
		Expect(repository.calls).To(BeEmpty())
	})
})
