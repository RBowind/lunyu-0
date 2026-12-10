package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
	walletapp "lunyu/internal/app/wallet"
)

func newWalletRepository() *postgres.WalletRepository {
	return postgres.NewWalletRepository(pool)
}

var _ = Describe("钱包扣费", func() {
	var (
		repository *postgres.WalletRepository
		accountID  string
	)

	BeforeEach(func() {
		migrate()
		repository = newWalletRepository()
		item, _, err := newAccountRepository().Provision(context.Background(), "acc-ref-1", time.Now())
		Expect(err).NotTo(HaveOccurred())
		accountID = item.ID
	})

	It("首字计一条：写一条扣费流水并把余额减 40", func(ctx SpecContext) {
		result, err := repository.Charge(ctx, "acc-ref-1", "round-1", "message-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(walletapp.ChargeApplied))
		Expect(result.BalanceFish).To(Equal(int64(9_960)))
		Expect(balanceOf(ctx, accountID)).To(Equal(int64(9_960)))

		var (
			kind    string
			amount  int
			refType string
			refID   string
		)
		Expect(pool.QueryRow(ctx,
			"select kind, amount_fish, ref_type, ref_id from ledger_entries where idempotency_key = $1", "message-1",
		).Scan(&kind, &amount, &refType, &refID)).To(Succeed())
		Expect(kind).To(Equal("charge"))
		Expect(amount).To(Equal(-40))
		Expect(refType).To(Equal("round"))
		Expect(refID).To(Equal("round-1"))
	})

	It("同一应答重复请求不重复扣", func(ctx SpecContext) {
		_, err := repository.Charge(ctx, "acc-ref-1", "round-1", "message-1", time.Now())
		Expect(err).NotTo(HaveOccurred())

		second, err := repository.Charge(ctx, "acc-ref-1", "round-1", "message-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(second.Status).To(Equal(walletapp.ChargeRepeated))
		Expect(second.BalanceFish).To(Equal(int64(9_960)))
		Expect(balanceOf(ctx, accountID)).To(Equal(int64(9_960)))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(2))
	})

	It("余额不足一条时不写流水也不动余额", func(ctx SpecContext) {
		_, err := pool.Exec(ctx, "update wallets set balance_fish = 20 where account_id = $1", accountID)
		Expect(err).NotTo(HaveOccurred())

		result, err := repository.Charge(ctx, "acc-ref-1", "round-1", "message-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Status).To(Equal(walletapp.ChargeInsufficient))
		Expect(result.BalanceFish).To(Equal(int64(20)))
		Expect(balanceOf(ctx, accountID)).To(Equal(int64(20)))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))
	})

	It("并发两笔扣减只成功一次，余额不为负", func(ctx SpecContext) {
		_, err := pool.Exec(ctx, "update wallets set balance_fish = 40 where account_id = $1", accountID)
		Expect(err).NotTo(HaveOccurred())

		var (
			wait    sync.WaitGroup
			results [2]walletapp.ChargeResult
			errs    [2]error
		)
		for index := range results {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				results[index], errs[index] = repository.Charge(
					context.Background(), "acc-ref-1", "round-1", fmt.Sprintf("message-%d", index), time.Now(),
				)
			}(index)
		}
		wait.Wait()

		Expect(errs[0]).NotTo(HaveOccurred())
		Expect(errs[1]).NotTo(HaveOccurred())
		statuses := map[walletapp.ChargeStatus]int{}
		for _, result := range results {
			statuses[result.Status]++
		}
		Expect(statuses[walletapp.ChargeApplied]).To(Equal(1))
		Expect(statuses[walletapp.ChargeInsufficient]).To(Equal(1))
		Expect(balanceOf(ctx, accountID)).To(Equal(int64(0)))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(2))
	})

	It("读余额：新账号是 10,000，没有钱包行的账号返回明确错误", func(ctx SpecContext) {
		balance, err := repository.Balance(ctx, "acc-ref-1")
		Expect(err).NotTo(HaveOccurred())
		Expect(balance).To(Equal(int64(10_000)))

		_, err = repository.Balance(ctx, "acc-ref-missing")
		Expect(err).To(MatchError(walletapp.ErrWalletMissing))
	})
})
