package postgres_test

import (
	"net/netip"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
)

var _ = Describe("游客剩余次数只读查询", func() {
	var (
		base = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
		ip1  = netip.MustParseAddr("203.0.113.9")
	)

	BeforeEach(func() {
		migrate()
	})

	It("没有记录时按零次已用返回", func(ctx SpecContext) {
		remaining, err := postgres.NewGuestQuotaRepository(pool).Remaining(ctx, "device-new", ip1, base)

		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(Equal(3))
	})

	It("扣减后返回剩余次数", func(ctx SpecContext) {
		repo := postgres.NewGuestQuotaRepository(pool)
		Expect(repo.Consume(ctx, "device-1", ip1, base)).To(Succeed())

		remaining, err := repo.Remaining(ctx, "device-1", ip1, base)

		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(Equal(2))
	})

	It("设备与出口取较小值", func(ctx SpecContext) {
		repo := postgres.NewGuestQuotaRepository(pool)
		Expect(repo.Consume(ctx, "device-1", ip1, base)).To(Succeed())
		_, err := pool.Exec(ctx,
			"update guest_ip_usage set free_used = 3 where ip = $1::inet", "203.0.113.9")
		Expect(err).NotTo(HaveOccurred())

		remaining, err := repo.Remaining(ctx, "device-1", ip1, base)

		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(BeZero())
	})

	It("出口窗口到期后只按设备侧剩余", func(ctx SpecContext) {
		repo := postgres.NewGuestQuotaRepository(pool)
		_, err := pool.Exec(ctx,
			"insert into guest_devices (device_id, free_used) values ($1, 1)", "device-1")
		Expect(err).NotTo(HaveOccurred())
		_, err = pool.Exec(ctx,
			"insert into guest_ip_usage (ip, free_used, window_started_at) values ($1::inet, 3, $2)",
			"203.0.113.9", base.Add(-31*24*time.Hour))
		Expect(err).NotTo(HaveOccurred())

		remaining, err := repo.Remaining(ctx, "device-1", ip1, base)

		Expect(err).NotTo(HaveOccurred())
		Expect(remaining).To(Equal(2))
	})
})
