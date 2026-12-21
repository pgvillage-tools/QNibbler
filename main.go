// QNibbler - Nibble-IT PostgreSQL Database Browser.
//
// A query tree on the left (from a JSON file, or the built-in starter
// library), results as a sortable grid and as a chart on the right, and a
// one-click HTML health report.
package main

import (
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"QNibbler/internal/glcheck"
)

func main() {
	// Windows without OpenGL 2.1 (a virtual desktop without 3D graphics): say
	// why and stop, instead of running on without a window
	if msg := glcheck.Problem(); msg != "" {
		glcheck.Alert("QNibbler", msg)
		os.Exit(1)
	}
	a := app.NewWithID("nl.nibble-it.qnibbler")
	a.SetIcon(appIcon)
	w := a.NewWindow("QNibbler – Nibble-IT PostgreSQL Database Browser " + version)
	u := newUI(a, w)
	w.SetContent(u.build())
	w.SetMainMenu(u.menu())
	w.Resize(fyne.NewSize(1280, 800))
	w.SetOnClosed(u.shutdown)
	w.Show()
	u.start()
	a.Run()
}
