package optsql

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package optsql: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestOptsql(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "optsql")
}
