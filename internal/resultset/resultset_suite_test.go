package resultset

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package resultset: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestResultset(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "resultset")
}
