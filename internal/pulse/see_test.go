package pulse

import (
	"testing"

	"QNibbler/internal/querylib"
)

// Every tile opens a query of the built-in library.
func TestTilesSeeBuiltinQueries(t *testing.T) {
	lib := querylib.Starter()
	for i, tile := range Tiles {
		n := lib.Find(tile.See)
		if n == nil || n.IsFolder() {
			t.Errorf("tile %d (%s): %q is not a query of the built-in library", i, tile.Title, tile.See)
		}
	}
}
