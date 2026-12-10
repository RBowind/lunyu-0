package postgres_test

import (
	"context"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
)

func newAccountRepository() *postgres.AccountRepository {
	return postgres.NewAccountRepository(pool)
}

func countRows(ctx context.Context, table string) int {
	var count int
	Expect(pool.QueryRow(ctx, "select count(*) from "+table).Scan(&count)).To(Succeed())
	return count
}

func balanceOf(ctx context.Context, accountID string) int64 {
	var balance int64
	Expect(pool.QueryRow(ctx, "select balance_fish from wallets where account_id = $1", accountID).Scan(&balance)).To(Succeed())
	return balance
}

var _ = Describe("账号与初始额度", func() {
	var repository *postgres.AccountRepository

	BeforeEach(func() {
		migrate()
		repository = newAccountRepository()
	})

	It("首次开户在一条事务里写入账号、余额与 10,000 的初始流水", func(ctx SpecContext) {
		item, balance, err := repository.Provision(ctx, "acc-ref-1", time.Now())

		Expect(err).NotTo(HaveOccurred())
		Expect(item.ID).NotTo(BeEmpty())
		Expect(item.Ref).To(Equal("acc-ref-1"))
		Expect(item.ProfileCompleted()).To(BeFalse())
		Expect(balance).To(Equal(int64(10_000)))
		Expect(countRows(ctx, "accounts")).To(Equal(1))
		Expect(countRows(ctx, "wallets")).To(Equal(1))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))

		var (
			kind    string
			amount  int
			refType string
			refID   string
			key     string
		)
		Expect(pool.QueryRow(ctx,
			"select kind, amount_fish, ref_type, ref_id, idempotency_key from ledger_entries",
		).Scan(&kind, &amount, &refType, &refID, &key)).To(Succeed())
		Expect(kind).To(Equal("grant_initial"))
		Expect(amount).To(Equal(10_000))
		Expect(refType).To(Equal("account"))
		Expect(refID).To(Equal(item.ID))
		Expect(key).NotTo(BeEmpty())
	})

	It("同一账号标识重复请求只入账一次", func(ctx SpecContext) {
		first, firstBalance, err := repository.Provision(ctx, "acc-ref-2", time.Now())
		Expect(err).NotTo(HaveOccurred())
		second, secondBalance, err := repository.Provision(ctx, "acc-ref-2", time.Now())
		Expect(err).NotTo(HaveOccurred())

		Expect(second.ID).To(Equal(first.ID))
		Expect(secondBalance).To(Equal(firstBalance))
		Expect(countRows(ctx, "accounts")).To(Equal(1))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))
		Expect(balanceOf(ctx, first.ID)).To(Equal(int64(10_000)))
	})

	It("并发首次请求只建一个账号、只入账一次", func(ctx SpecContext) {
		const workers = 8
		var waitGroup sync.WaitGroup
		ids := make([]string, workers)
		balances := make([]int64, workers)
		errors := make([]error, workers)
		start := make(chan struct{})

		for index := 0; index < workers; index++ {
			waitGroup.Add(1)
			go func(slot int) {
				defer waitGroup.Done()
				<-start
				item, balance, err := repository.Provision(context.Background(), "acc-ref-race", time.Now())
				ids[slot] = item.ID
				balances[slot] = balance
				errors[slot] = err
			}(index)
		}
		close(start)
		waitGroup.Wait()

		for index := 0; index < workers; index++ {
			Expect(errors[index]).NotTo(HaveOccurred())
			Expect(ids[index]).To(Equal(ids[0]))
			Expect(balances[index]).To(Equal(int64(10_000)))
		}
		Expect(countRows(ctx, "accounts")).To(Equal(1))
		Expect(countRows(ctx, "wallets")).To(Equal(1))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))
	})

	It("写资料后 profile_completed_at 落库，未知账号按未完成处理", func(ctx SpecContext) {
		item, _, err := repository.Provision(ctx, "acc-ref-3", time.Now())
		Expect(err).NotTo(HaveOccurred())

		completed, err := repository.ProfileCompleted(ctx, "acc-ref-3")
		Expect(err).NotTo(HaveOccurred())
		Expect(completed).To(BeFalse())

		at := time.Now().UTC().Truncate(time.Millisecond)
		Expect(repository.UpdateProfile(ctx, item.ID, "阿鱼", "灯", at)).To(Succeed())

		completed, err = repository.ProfileCompleted(ctx, "acc-ref-3")
		Expect(err).NotTo(HaveOccurred())
		Expect(completed).To(BeTrue())

		var (
			nick string
			mark string
		)
		Expect(pool.QueryRow(ctx, "select nick, avatar_mark from accounts where account_ref = $1", "acc-ref-3").
			Scan(&nick, &mark)).To(Succeed())
		Expect(nick).To(Equal("阿鱼"))
		Expect(mark).To(Equal("灯"))

		completed, err = repository.ProfileCompleted(ctx, "acc-ref-missing")
		Expect(err).NotTo(HaveOccurred())
		Expect(completed).To(BeFalse())
	})

	It("重复写资料不重复发放初始额度", func(ctx SpecContext) {
		item, _, err := repository.Provision(ctx, "acc-ref-4", time.Now())
		Expect(err).NotTo(HaveOccurred())
		Expect(repository.UpdateProfile(ctx, item.ID, "阿鱼", "鱼", time.Now())).To(Succeed())
		Expect(repository.UpdateProfile(ctx, item.ID, "阿墨", "墨", time.Now())).To(Succeed())

		_, balance, err := repository.Provision(ctx, "acc-ref-4", time.Now())
		Expect(err).NotTo(HaveOccurred())
		Expect(balance).To(Equal(int64(10_000)))
		Expect(countRows(ctx, "ledger_entries")).To(Equal(1))
	})
})

var _ = Describe("余额与流水", func() {
	It("余额等于该账号流水合计", func(ctx SpecContext) {
		migrate()
		repository := postgres.NewAccountRepository(pool)
		item, _, err := repository.Provision(ctx, "acc-ref-5", time.Now())
		Expect(err).NotTo(HaveOccurred())

		var sum int64
		Expect(pool.QueryRow(ctx,
			"select coalesce(sum(amount_fish), 0) from ledger_entries where account_id = $1", item.ID,
		).Scan(&sum)).To(Succeed())
		Expect(balanceOf(ctx, item.ID)).To(Equal(sum))
		Expect(sum).To(Equal(int64(10_000)))
	})
})
