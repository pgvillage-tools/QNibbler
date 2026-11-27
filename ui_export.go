package main

import (
	"bytes"
	"fmt"
	"io"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/resultset"
)

// Exporting a result: one Export… button under each grid opens a menu to copy
// the result (CSV, or tab-separated for pasting into a spreadsheet) or save it
// (CSV, JSON, Excel). The Query menu has the same items for the main result.

type exportFormat struct {
	label string // "CSV", "JSON", "Excel"
	ext   string
	write func(r *resultset.Result, w io.Writer, name string) (note string, err error)
}

var (
	fmtCSV = exportFormat{"CSV", ".csv", func(r *resultset.Result, w io.Writer, _ string) (string, error) {
		return "", r.WriteCSV(w)
	}}
	fmtTSV = exportFormat{"tab-separated text", ".tsv", func(r *resultset.Result, w io.Writer, _ string) (string, error) {
		return "", r.WriteTSV(w)
	}}
	fmtJSON = exportFormat{"JSON", ".json", func(r *resultset.Result, w io.Writer, _ string) (string, error) {
		return "", r.WriteJSON(w)
	}}
	fmtXLSX = exportFormat{"Excel", ".xlsx", func(r *resultset.Result, w io.Writer, name string) (string, error) {
		skipped, err := r.WriteXLSX(w, name)
		if skipped > 0 {
			return fmt.Sprintf(" (%s rows left out: Excel holds at most 1,048,576 rows)", resultset.Thousands(skipped)), err
		}
		return "", err
	}}
)

// exportMenu: the items of the Export… button (and of Query > Export result).
func (g *gridView) exportMenu() *fyne.Menu {
	return fyne.NewMenu("Export",
		fyne.NewMenuItem("Copy as CSV", func() { g.copyAs(fmtCSV) }),
		fyne.NewMenuItem("Copy for a spreadsheet (tab-separated)", func() { g.copyAs(fmtTSV) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Save as CSV…", func() { g.saveAs(fmtCSV) }),
		fyne.NewMenuItem("Save as JSON…", func() { g.saveAs(fmtJSON) }),
		fyne.NewMenuItem("Save as Excel (.xlsx)…", func() { g.saveAs(fmtXLSX) }),
	)
}

// newExportButton: the Export… button; the menu opens just above it.
func (g *gridView) newExportButton() *widget.Button {
	var btn *widget.Button
	btn = widget.NewButton("Export…", func() {
		if !g.res.HasColumns() {
			g.u.setStatus("No result to export")
			return
		}
		m := widget.NewPopUpMenu(g.exportMenu(), g.u.w.Canvas())
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(btn)
		size := m.MinSize()
		pos = pos.Add(fyne.NewPos(btn.Size().Width-size.Width, -size.Height))
		if pos.X < 0 {
			pos.X = 0
		}
		if pos.Y < 0 {
			pos.Y = 0
		}
		m.ShowAtPosition(pos)
	})
	return btn
}

// exportName: the base of a file name (and the Excel sheet name).
func (g *gridView) exportName() string {
	if g.title != nil && g.title.Text != "" {
		return g.title.Text
	}
	if g.u.current != nil {
		return g.u.current.Name
	}
	return "result"
}

// loadedNote: a remark when the grid holds fewer rows than the query returned.
func (g *gridView) loadedNote() string {
	switch {
	case g.filtered():
		return fmt.Sprintf(" (filtered: %s of %s rows)", resultset.Thousands(len(g.res.Rows)), resultset.Thousands(len(g.full.Rows)))
	case g.full.Truncated():
		return fmt.Sprintf(" (the %s rows loaded, of %s)", resultset.Thousands(len(g.full.Rows)), resultset.Thousands(g.full.TotalRows))
	}
	return ""
}

func (g *gridView) copyAs(f exportFormat) {
	if !g.res.HasColumns() {
		g.u.setStatus("No result to copy")
		return
	}
	var b bytes.Buffer
	if _, err := f.write(g.res, &b, g.exportName()); err != nil {
		dialog.ShowError(err, g.u.w)
		return
	}
	g.u.w.Clipboard().SetContent(b.String())
	g.u.setStatus(fmt.Sprintf("Copied %s rows as %s%s", resultset.Thousands(len(g.res.Rows)), f.label, g.loadedNote()))
}

func (g *gridView) saveAs(f exportFormat) {
	res := g.res // the result as it is now (sorted as shown), even if a new one arrives
	if !res.HasColumns() {
		g.u.setStatus("No result to export")
		return
	}
	name := g.exportName()
	note := g.loadedNote()
	d := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, g.u.w)
			return
		}
		if wc == nil {
			return
		}
		extra, werr := f.write(res, wc, name)
		cerr := wc.Close()
		if e := firstErr(werr, cerr); e != nil {
			dialog.ShowError(e, g.u.w)
			return
		}
		g.u.setStatus(fmt.Sprintf("Saved %s rows as %s to %s%s%s", resultset.Thousands(len(res.Rows)), f.label, wc.URI().Path(), note, extra))
	}, g.u.w)
	d.SetFileName(safeFileName(name) + "_" + time.Now().Format("2006-01-02_1504") + f.ext)
	d.Resize(fyne.NewSize(800, 560))
	d.Show()
}
