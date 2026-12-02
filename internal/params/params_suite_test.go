package params

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package params: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestParams(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "params")
}
