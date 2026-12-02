package catalog_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCatalogApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "目录用例")
}
