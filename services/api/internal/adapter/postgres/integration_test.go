package postgres_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/postgres"
	"lunyu/internal/domain/catalog"
)

func TestPostgresIntegration(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "PostgreSQL 存储层集成")
}

var (
	pool       *pgxpool.Pool
	repository *postgres.SageRepository
)

// testDatabaseName 报告库名是否带测试标记：_test 后缀或 _fix 段（如 lunyu_fix_a）。
func testDatabaseName(name string) bool {
	if strings.HasSuffix(name, "_test") {
		return true
	}
	for _, part := range strings.Split(name, "_") {
		if part == "fix" {
			return true
		}
	}
	return false
}

var _ = BeforeSuite(func() {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://born@127.0.0.1:5432/lunyu_test?sslmode=disable"
	}
	config, err := pgxpool.ParseConfig(url)
	Expect(err).NotTo(HaveOccurred())
	// 这套用例会反复重建 public schema：库名不带测试标记时直接拒绝，避免误清开发库。
	Expect(testDatabaseName(config.ConnConfig.Database)).To(BeTrue(),
		"TEST_DATABASE_URL 的库名必须带 _test 后缀或 _fix 段，当前是 %q", config.ConnConfig.Database)
	pool, err = pgxpool.NewWithConfig(context.Background(), config)
	Expect(err).NotTo(HaveOccurred())
	Expect(pool.Ping(context.Background())).To(Succeed())
	repository = postgres.NewSageRepository(pool)
})

var _ = AfterSuite(func() {
	if pool != nil {
		pool.Close()
	}
})

var _ = BeforeEach(func() {
	resetSchema()
})

func resetSchema() {
	_, err := pool.Exec(context.Background(), "drop schema if exists public cascade; create schema public;")
	Expect(err).NotTo(HaveOccurred())
}

func migrate() {
	Expect(postgres.Migrate(context.Background(), pool)).To(Succeed())
}

func countSages() int {
	var count int
	Expect(pool.QueryRow(context.Background(), "select count(*) from sages").Scan(&count)).To(Succeed())
	return count
}

var _ = Describe("迁移", func() {
	It("从空库一路建到最新", func() {
		migrate()

		var tableCount int
		Expect(pool.QueryRow(context.Background(),
			"select count(*) from information_schema.tables where table_schema = 'public' and table_name in ('sages','schema_migrations','conversations','rounds','messages','guest_devices','guest_ip_usage','accounts','wallets','ledger_entries','invite_codes','redeem_codes','code_redemptions')",
		).Scan(&tableCount)).To(Succeed())
		Expect(tableCount).To(Equal(13))
		Expect(countSages()).To(Equal(54))

		var humanCount int
		Expect(pool.QueryRow(context.Background(),
			"select count(*) from sages where character_type = 'human'").Scan(&humanCount)).To(Succeed())
		Expect(humanCount).To(Equal(6))

		rows, err := pool.Query(context.Background(),
			"select sea_group, count(*) from sages group by sea_group")
		Expect(err).NotTo(HaveOccurred())
		defer rows.Close()
		groups := 0
		for rows.Next() {
			var (
				group string
				count int
			)
			Expect(rows.Scan(&group, &count)).To(Succeed())
			Expect(group).NotTo(BeEmpty())
			Expect(count).To(Equal(6))
			groups++
		}
		Expect(rows.Err()).NotTo(HaveOccurred())
		Expect(groups).To(Equal(9))
	})

	It("重复执行不重复应用", func() {
		migrate()
		migrate()

		var applied int
		Expect(pool.QueryRow(context.Background(), "select count(*) from schema_migrations").Scan(&applied)).To(Succeed())
		Expect(applied).To(Equal(11))
		Expect(countSages()).To(Equal(54))
	})

	It("种子重跑不产生重复", func() {
		migrate()
		_, err := pool.Exec(context.Background(),
			"delete from schema_migrations where version in ('000002_seed_sages', '000011_sages_sea_groups')")
		Expect(err).NotTo(HaveOccurred())

		migrate()

		Expect(countSages()).To(Equal(54))
	})

	It("重跑种子不把已下架的智者改回上架", func() {
		migrate()
		_, err := pool.Exec(context.Background(), "update sages set status = 'offline' where id = 3")
		Expect(err).NotTo(HaveOccurred())
		_, err = pool.Exec(context.Background(),
			"delete from schema_migrations where version in ('000002_seed_sages', '000011_sages_sea_groups')")
		Expect(err).NotTo(HaveOccurred())

		migrate()

		var status string
		Expect(pool.QueryRow(context.Background(), "select status from sages where id = 3").Scan(&status)).To(Succeed())
		Expect(status).To(Equal("offline"))
	})
})

var _ = Describe("取上架智者", func() {
	BeforeEach(func() {
		migrate()
	})

	It("返回 54 位在线智者并按排序位排列", func(ctx SpecContext) {
		sages, err := repository.ListOnline(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(sages).To(HaveLen(54))
		Expect(sages[0].ID).To(Equal(4))
		Expect(sages[0].SortOrder).To(Equal(0))
		Expect(sages[0].SeaGroup).To(Equal("human_sages"))
		Expect(sages[0].CharacterType).To(Equal("human"))
		for i := 1; i < len(sages); i++ {
			Expect(sages[i].SortOrder).To(BeNumerically(">", sages[i-1].SortOrder))
		}
	})

	It("下发字段完整且生卒串按规则派生", func(ctx SpecContext) {
		sages, err := repository.ListOnline(ctx)

		Expect(err).NotTo(HaveOccurred())
		for _, sage := range sages {
			Expect(sage.Name).NotTo(BeEmpty())
			Expect(sage.Title).NotTo(BeEmpty())
			Expect(sage.Thoughts).NotTo(BeEmpty())
			Expect(sage.PortraitURL).To(Equal("assets/portraits/sage-" + itoa(sage.ID) + ".webp"))
			Expect(sage.Welcome).NotTo(BeEmpty())
			Expect(sage.Questions).To(HaveLen(3))
			Expect(sage.Status).To(Equal(catalog.StatusOnline))
			Expect(sage.LifeLabel).To(Equal(catalog.DeriveLifeLabel(sage.BirthLabel, sage.DeathLabel)))
			Expect(sage.SeaGroup).NotTo(BeEmpty())
			Expect(sage.CharacterType).To(BeElementOf("human", "original"))
		}
	})

	It("库里保存的生卒串与派生规则一致", func(ctx SpecContext) {
		rows, err := pool.Query(ctx, "select id, birth_label, death_label, life_label from sages order by id")
		Expect(err).NotTo(HaveOccurred())
		defer rows.Close()
		var checked int
		for rows.Next() {
			var (
				id                   int
				birth, death, stored string
			)
			Expect(rows.Scan(&id, &birth, &death, &stored)).To(Succeed())
			Expect(stored).To(Equal(catalog.DeriveLifeLabel(birth, death)), "id %d", id)
			checked++
		}
		Expect(rows.Err()).NotTo(HaveOccurred())
		Expect(checked).To(Equal(54))
	})

	It("下架智者不出现在目录里", func(ctx SpecContext) {
		_, err := pool.Exec(ctx, "update sages set status = 'offline' where id = 3")
		Expect(err).NotTo(HaveOccurred())

		sages, err := repository.ListOnline(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(sages).To(HaveLen(53))
		for _, sage := range sages {
			Expect(sage.ID).NotTo(Equal(3))
		}
	})
})

func itoa(n int) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var buffer [12]byte
	position := len(buffer)
	for n > 0 {
		position--
		buffer[position] = digits[n%10]
		n /= 10
	}
	return string(buffer[position:])
}
