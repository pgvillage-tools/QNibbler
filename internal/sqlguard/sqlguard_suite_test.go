package sqlguard

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package sqlguard: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestSqlguard(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "sqlguard")
}
