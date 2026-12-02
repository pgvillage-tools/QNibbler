package eggs

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package eggs: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestEggs(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "eggs")
}
