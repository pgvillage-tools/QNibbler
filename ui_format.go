package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/optsql"
	"QNibbler/internal/sqlfmt"
)

// SQL formatting: the Format button in the SQL tab and under the SQL fields of
// the edit dialog. Only whitespace and the case of SQL keywords change;
// sqlfmt checks the result token by token and refuses anything else.

// formatSQL formats text. It returns the new text and a short message.
func formatSQL(text string) (string, string, bool) {
	out, err := sqlfmt.Format(text)
	out = optsql.Layout(out) // optional parts [[ … ]] on lines of their own (ui_optsql.go)
	switch {
	case err != nil:
		return text, err.Error(), false
	case out == text:
		return text, "the SQL is already formatted", true
	}
	return out, "SQL formatted (only layout and keyword case changed)", true
}

// formatEditor formats the SQL in the SQL tab.
func (u *appUI) formatEditor() {
	out, msg, ok := formatSQL(u.editor.Text)
	if !ok {
		dialog.ShowInformation("Format", msg, u.w)
		return
	}
	if out != u.editor.Text {
		u.editor.SetText(out)
	}
	u.setStatus(msg)
}

// withFormat puts a small Format button under a SQL field of the edit dialog.
func (u *appUI) withFormat(e *widget.Entry) fyne.CanvasObject {
	btn := widget.NewButtonWithIcon("Format", theme.MenuIcon(), func() {
		out, msg, ok := formatSQL(e.Text)
		if !ok {
			dialog.ShowInformation("Format", msg, u.w)
			return
		}
		if out != e.Text {
			e.SetText(out)
		}
	})
	btn.Importance = widget.LowImportance
	return container.NewBorder(nil, container.NewHBox(layout.NewSpacer(), btn), nil, nil, e)
}
