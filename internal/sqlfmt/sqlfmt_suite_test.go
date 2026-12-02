package sqlfmt

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package sqlfmt: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestSqlfmt(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "sqlfmt")
}
