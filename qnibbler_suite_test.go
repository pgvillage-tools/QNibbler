package main

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The Ginkgo suite of QNibbler's main package (the window logic that can be
// tested without a screen): go test ./... runs it, or ginkgo -r -v for the
// readable output of all packages.
func TestQNibbler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "QNibbler")
}
