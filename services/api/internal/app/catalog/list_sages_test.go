package catalog_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	app "lunyu/internal/app/catalog"
	"lunyu/internal/domain/catalog"
)

type fakeRepository struct {
	sages []catalog.Sage
	err   error
	calls int
}

func (f *fakeRepository) ListOnline(context.Context) ([]catalog.Sage, error) {
	f.calls++
	return f.sages, f.err
}

type fakeCache struct {
	value app.Directory
	hit   bool
	saved *app.Directory
}

func (f *fakeCache) Load(context.Context) (app.Directory, bool) {
	return f.value, f.hit
}

func (f *fakeCache) Store(_ context.Context, directory app.Directory) {
	f.saved = &directory
}

var _ = Describe("取智者目录", func() {
	var (
		repo  *fakeRepository
		cache *fakeCache
		use   *app.ListSages
	)

	BeforeEach(func() {
		repo = &fakeRepository{}
		cache = &fakeCache{}
		use = app.NewListSages(repo, cache)
	})

	Context("缓存已有上一次结果", func() {
		It("直接返回缓存且不回源", func() {
			cache.value = app.Directory{Items: []catalog.Sage{{ID: 3, Name: "孔子"}}}
			cache.hit = true

			got, err := use.Execute(context.Background())

			Expect(err).NotTo(HaveOccurred())
			Expect(got.Items).To(HaveLen(1))
			Expect(repo.calls).To(BeZero())
		})
	})

	Context("缓存为空", func() {
		It("回源并把结果写入缓存", func() {
			repo.sages = []catalog.Sage{{ID: 3, Name: "孔子"}, {ID: 1, Name: "苏格拉底"}}

			got, err := use.Execute(context.Background())

			Expect(err).NotTo(HaveOccurred())
			Expect(got.Items).To(HaveLen(2))
			Expect(got.Total()).To(Equal(2))
			Expect(repo.calls).To(Equal(1))
			Expect(cache.saved).NotTo(BeNil())
			Expect(cache.saved.Items).To(HaveLen(2))
		})

		It("目录为空时返回空列表而不是 nil", func() {
			got, err := use.Execute(context.Background())

			Expect(err).NotTo(HaveOccurred())
			Expect(got.Items).NotTo(BeNil())
			Expect(got.Items).To(BeEmpty())
		})
	})

	Context("回源失败且没有缓存", func() {
		It("返回不可用错误", func() {
			repo.err = errors.New("connection refused")

			_, err := use.Execute(context.Background())

			Expect(errors.Is(err, app.ErrUnavailable)).To(BeTrue())
			Expect(cache.saved).To(BeNil())
		})
	})
})
