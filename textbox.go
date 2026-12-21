package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// textBox is a multi-line text field (a description, advice, an introduction)
// where Tab moves on to the next field, as in every other field. Fyne lets a
// multi-line entry keep Tab and type a tab character, which nobody wants in
// prose; the SQL boxes keep Tab for indentation.
type textBox struct {
	widget.Entry
}

func newTextBox() *textBox {
	e := &textBox{}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.ExtendBaseWidget(e)
	return e
}

// AcceptsTab: no, Tab goes to the next field.
func (e *textBox) AcceptsTab() bool { return false }

// TypedRune drops a typed tab character. On Windows the window layer delivers
// Tab also as a character, which a multi-line entry would insert even when the
// focus moves on (on macOS that character does not come).
func (e *textBox) TypedRune(r rune) {
	if r == '\t' {
		return
	}
	e.Entry.TypedRune(r)
}
