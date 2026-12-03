package catalog_test

import (
	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/domain/catalog"
)

var _ = Describe("生卒展示串", func() {
	DescribeTable("按设计源的写法派生",
		func(birth, death, want string) {
			Expect(catalog.DeriveLifeLabel(birth, death)).To(Equal(want))
		},
		Entry("公元前与公元前", "公元前551年", "公元前479年", "前551 — 前479"),
		Entry("约数去掉约", "约公元前571年", "约公元前471年", "前571 — 前471"),
		Entry("公元去掉前缀", "公元155年", "公元220年", "155 — 220"),
		Entry("公历直接取年", "1472年", "1529年", "1472 — 1529"),
		Entry("在世保留", "1930年", "在世", "1930 — 在世"),
		Entry("约数加在世", "约公元1155年", "在世", "1155 — 在世"),
		Entry("只有生年", "公元前551年", "", "前551"),
		Entry("只有卒年", "", "公元前479年", "前479"),
		Entry("都为空", "", "", ""),
		Entry("去掉首尾空白", " 公元前551年 ", " 公元前479年 ", "前551 — 前479"),
	)
})
