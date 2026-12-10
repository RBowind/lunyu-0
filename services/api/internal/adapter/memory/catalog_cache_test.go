package memory_test

import (
	"context"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/adapter/memory"
	app "lunyu/internal/app/catalog"
	"lunyu/internal/domain/catalog"
)

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

func TestMemory(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "进程内缓存")
}

var _ = Describe("目录缓存", func() {
	var (
		fc    *fakeClock
		cache *memory.CatalogCache
	)

	BeforeEach(func() {
		fc = &fakeClock{now: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
		var err error
		cache, err = memory.NewCatalogCache(time.Minute, fc)
		Expect(err).NotTo(HaveOccurred())
	})

	It("写入后能读到同一份目录", func() {
		want := app.Directory{Items: []catalog.Sage{{ID: 3, Name: "孔子"}}}
		cache.Store(context.Background(), want)

		got, ok := cache.Load(context.Background())

		Expect(ok).To(BeTrue())
		Expect(got.Items).To(Equal(want.Items))
	})

	It("超过 TTL 后视为未命中", func() {
		cache.Store(context.Background(), app.Directory{Items: []catalog.Sage{{ID: 3}}})
		fc.now = fc.now.Add(time.Minute)

		_, ok := cache.Load(context.Background())

		Expect(ok).To(BeFalse())
	})

	It("TTL 非法时拒绝创建", func() {
		_, err := memory.NewCatalogCache(0, fc)

		Expect(err).To(HaveOccurred())
	})
})
