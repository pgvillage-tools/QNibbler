package querylib

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package querylib: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestQuerylib(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "querylib")
}
