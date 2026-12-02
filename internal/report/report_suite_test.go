package report

import (
	"testing"

	g "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package report: go test ./... runs it, or ginkgo -r -v
// for the readable output. Ginkgo is imported as g here: its Report type would
// clash with this package's Report.
func TestReport(t *testing.T) {
	RegisterFailHandler(g.Fail)
	g.RunSpecs(t, "report")
}
