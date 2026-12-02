package pulse

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package pulse: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestPulse(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "pulse")
}
