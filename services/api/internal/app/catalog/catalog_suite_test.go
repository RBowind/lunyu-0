package catalog_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入
)

func TestCatalogApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "目录用例")
}
