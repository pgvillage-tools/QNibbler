package main

import (
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// sqlEntry is the SQL editor: a monospace multi-line entry where
// Cmd/Ctrl+Enter and F5 run the SQL.
type sqlEntry struct {
	widget.Entry
	onRun func()
}

func newSQLEntry(onRun func()) *sqlEntry {
	e := &sqlEntry{onRun: onRun}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapOff
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.ExtendBaseWidget(e)
	return e
}

// TypedShortcut catches Cmd/Ctrl+Enter before the entry inserts a new line.
func (e *sqlEntry) TypedShortcut(s fyne.Shortcut) {
	if cs, ok := s.(*desktop.CustomShortcut); ok &&
		(cs.KeyName == fyne.KeyReturn || cs.KeyName == fyne.KeyEnter) &&
		cs.Modifier&(fyne.KeyModifierControl|fyne.KeyModifierSuper) != 0 {
		e.onRun()
		return
	}
	e.Entry.TypedShortcut(s)
}

// TypedKey: F5 runs, everything else is normal typing.
func (e *sqlEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyF5 {
		e.onRun()
		return
	}
	e.Entry.TypedKey(k)
}

func isMac() bool { return runtime.GOOS == "darwin" }
