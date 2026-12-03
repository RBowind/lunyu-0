package postgres_test

import (
	"context"
	"errors"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
	walletapp "lunyu/internal/app/wallet"
	"lunyu/internal/domain/code"
)

func insertCode(table, code string, amount int, status string) {
	_, err := pool.Exec(context.Background(),
		"insert into "+table+" (code, amount_fish, status) values ($1, $2, $3)",
		code, amount, status,
	)
	Expect(err).NotTo(HaveOccurred())
}

func redemptionCount() int {
	return countRows(context.Background(), "code_redemptions")
}

func ledgerTotal(ctx context.Context, accountID string) int64 {
	var total int64
	Expect(pool.QueryRow(ctx,
		"select coalesce(sum(amount_fish), 0) from ledger_entries where account_id = $1", accountID,
	).Scan(&total)).To(Succeed())
	return total
}

var _ = Describe("补额码兑换", func() {
	var (
		repository *postgres.WalletRepository
		account1   string
	)

	BeforeEach(func() {
		migrate()
		repository = newWalletRepository()
		item1, _, err := newAccountRepository().Provision(context.Background(), "acc-ref-1", time.Now())
		Expect(err).NotTo(HaveOccurred())
		account1 = item1.ID
	})

	It("邀请码入账 50,000：兑换记录、流水与余额三者一致", func(ctx SpecContext) {
		insertCode("invite_codes", "INVITE-1", 50_000, "active")

		result, err := repository.Redeem(ctx, account1, "INVITE-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.AmountFish).To(Equal(int64(50_000)))
		Expect(result.BalanceFish).To(Equal(int64(60_000)))
		Expect(result.Kind).To(Equal(code.KindInvite))
		Expect(balanceOf(ctx, account1)).To(Equal(int64(60_000)))
		Expect(redemptionCount()).To(Equal(1))

		var (
			codeKind, storedCode, accountID string
			amount                          int
		)
		Expect(pool.QueryRow(ctx,
			"select code_kind, code, account_id, amount_fish from code_redemptions where code = 'INVITE-1'",
		).Scan(&codeKind, &storedCode, &accountID, &amount)).To(Succeed())
		Expect(codeKind).To(Equal("invite"))
		Expect(storedCode).To(Equal("INVITE-1"))
		Expect(accountID).To(Equal(account1))
		Expect(amount).To(Equal(50_000))

		var (
			ledgerKind, refType, refID string
			idempotencyKey             string
			ledgerAmount               int
		)
		Expect(pool.QueryRow(ctx,
			"select kind, amount_fish, ref_type, ref_id, idempotency_key from ledger_entries "+
				"where kind = 'invite'",
		).Scan(&ledgerKind, &ledgerAmount, &refType, &refID, &idempotencyKey)).To(Succeed())
		Expect(ledgerKind).To(Equal("invite"))
		Expect(ledgerAmount).To(Equal(50_000))
		Expect(refType).To(Equal("code"))
		var redemptionID string
		Expect(pool.QueryRow(ctx, "select id from code_redemptions").Scan(&redemptionID)).To(Succeed())
		Expect(refID).To(Equal(redemptionID))
		Expect(idempotencyKey).To(Equal(redemptionID))
		Expect(ledgerTotal(ctx, account1)).To(Equal(int64(60_000)))
	})

	It("同一邀请码对同一账号第二次判为已用过，不再入账", func(ctx SpecContext) {
		insertCode("invite_codes", "INVITE-1", 50_000, "active")
		_, err := repository.Redeem(ctx, account1, "INVITE-1", time.Now())
		Expect(err).NotTo(HaveOccurred())

		_, err = repository.Redeem(ctx, account1, "INVITE-1", time.Now())

		Expect(errors.Is(err, walletapp.ErrCodeUsed)).To(BeTrue())
		Expect(balanceOf(ctx, account1)).To(Equal(int64(60_000)))
		Expect(redemptionCount()).To(Equal(1))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(2))
	})

	It("同一邀请码换一个账号仍可兑换", func(ctx SpecContext) {
		insertCode("invite_codes", "INVITE-1", 50_000, "active")
		item2, _, err := newAccountRepository().Provision(ctx, "acc-ref-2", time.Now())
		Expect(err).NotTo(HaveOccurred())

		first, err := repository.Redeem(ctx, account1, "INVITE-1", time.Now())
		Expect(err).NotTo(HaveOccurred())
		second, err := repository.Redeem(ctx, item2.ID, "INVITE-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(first.BalanceFish).To(Equal(int64(60_000)))
		Expect(second.BalanceFish).To(Equal(int64(60_000)))
		Expect(redemptionCount()).To(Equal(2))
	})

	It("兑换码被第二个账号使用时判为已用过", func(ctx SpecContext) {
		insertCode("redeem_codes", "REDEEM-1", 10_000, "active")
		item2, _, err := newAccountRepository().Provision(ctx, "acc-ref-2", time.Now())
		Expect(err).NotTo(HaveOccurred())

		first, err := repository.Redeem(ctx, account1, "REDEEM-1", time.Now())
		Expect(err).NotTo(HaveOccurred())
		_, err = repository.Redeem(ctx, item2.ID, "REDEEM-1", time.Now())

		Expect(errors.Is(err, walletapp.ErrCodeUsed)).To(BeTrue())
		Expect(first.AmountFish).To(Equal(int64(10_000)))
		Expect(first.Kind).To(Equal(code.KindRedeem))
		Expect(balanceOf(ctx, item2.ID)).To(Equal(int64(10_000)))
		Expect(redemptionCount()).To(Equal(1))
	})

	It("作废与不存在的码按码无效返回，不写记录也不写流水", func(ctx SpecContext) {
		insertCode("invite_codes", "VOID-1", 50_000, "void")
		insertCode("redeem_codes", "VOID-2", 10_000, "void")

		for _, raw := range []string{"VOID-1", "VOID-2", "MISSING-1"} {
			_, err := repository.Redeem(ctx, account1, raw, time.Now())
			Expect(errors.Is(err, walletapp.ErrCodeInvalid)).To(BeTrue(), raw)
		}
		Expect(redemptionCount()).To(BeZero())
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))
		Expect(balanceOf(ctx, account1)).To(Equal(int64(10_000)))
	})

	It("额度按码表取值，不按码种写死", func(ctx SpecContext) {
		insertCode("invite_codes", "INVITE-CUSTOM", 12_345, "active")

		result, err := repository.Redeem(ctx, account1, "INVITE-CUSTOM", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(result.AmountFish).To(Equal(int64(12_345)))
		Expect(result.BalanceFish).To(Equal(int64(22_345)))
	})

	It("并发兑换同一兑换码只成功一次", func(ctx SpecContext) {
		insertCode("redeem_codes", "REDEEM-CONCURRENT", 10_000, "active")
		item2, _, err := newAccountRepository().Provision(ctx, "acc-ref-2", time.Now())
		Expect(err).NotTo(HaveOccurred())

		var (
			wait  sync.WaitGroup
			errs  [2]error
			got   [2]walletapp.RedeemResult
			order = []string{account1, item2.ID}
		)
		for index := range order {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				got[index], errs[index] = repository.Redeem(
					context.Background(), order[index], "REDEEM-CONCURRENT", time.Now(),
				)
			}(index)
		}
		wait.Wait()

		successes := 0
		used := 0
		for index := range order {
			switch {
			case errs[index] == nil:
				successes++
			case errors.Is(errs[index], walletapp.ErrCodeUsed):
				used++
			}
		}
		Expect(successes).To(Equal(1))
		Expect(used).To(Equal(1))
		Expect(redemptionCount()).To(Equal(1))
		Expect(balanceOf(ctx, account1) + balanceOf(ctx, item2.ID)).To(Equal(int64(30_000)))
	})
})
