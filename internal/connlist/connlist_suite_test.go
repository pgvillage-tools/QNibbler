package connlist

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package connlist: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestConnlist(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "connlist")
}
