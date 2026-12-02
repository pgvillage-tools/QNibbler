package datadir

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package datadir: go test ./... runs it, or ginkgo -r -v for
// the readable output.
func TestDatadir(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "datadir")
}
