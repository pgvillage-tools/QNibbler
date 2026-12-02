package locktree

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package locktree: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestLocktree(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "locktree")
}
