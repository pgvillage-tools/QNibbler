package glcheck_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of package glcheck: go test ./... runs it, or ginkgo -r -v
// for the readable output.
func TestGlcheck(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "glcheck")
}
