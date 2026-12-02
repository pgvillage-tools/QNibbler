package pulse

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/querylib"
)

var _ = Describe("Clicking a tile", func() {
	It("opens a query of the built-in library for every tile", func() {
		lib := querylib.Starter()
		for i, tile := range Tiles {
			n := lib.Find(tile.See)
			Expect(n).NotTo(BeNil(), "tile %d (%s): %q is not in the built-in library", i, tile.Title, tile.See)
			Expect(n.IsFolder()).To(BeFalse(), "tile %d (%s): %q is a folder", i, tile.Title, tile.See)
		}
	})
})
