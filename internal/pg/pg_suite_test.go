package pg

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package pg: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestPg(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "pg")
}
