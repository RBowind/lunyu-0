package wallet_test

import (
	"context"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/wallet"
)

func TestWalletApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "钱包用例")
}

var testNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

type chargeCall struct {
	accountRef string
	roundID    string
	messageID  string
	at         time.Time
}

type fakeRepository struct {
	balance      int64
	balanceErr   error
	balanceCalls []string
	result       app.ChargeResult
	chargeErr    error
	charges      []chargeCall
}

func (f *fakeRepository) Balance(_ context.Context, accountRef string) (int64, error) {
	f.balanceCalls = append(f.balanceCalls, accountRef)
	if f.balanceErr != nil {
		return 0, f.balanceErr
	}
	return f.balance, nil
}

func (f *fakeRepository) Charge(_ context.Context, accountRef, roundID, messageID string, at time.Time) (app.ChargeResult, error) {
	f.charges = append(f.charges, chargeCall{accountRef: accountRef, roundID: roundID, messageID: messageID, at: at})
	if f.chargeErr != nil {
		return app.ChargeResult{}, f.chargeErr
	}
	return f.result, nil
}
