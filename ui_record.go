package main

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/resultset"
)

// Right-click on the grid: every cell is a gridCell, a label that knows its
// row and column and opens the cell menu on a secondary tap (right click,
// or a two-finger click on a trackpad). A left click selects the cell in the
// table (see Tapped).

type gridCell struct {
	widget.Label
	g  *gridView
	id widget.TableCellID
}

func newGridCell(g *gridView) *gridCell {
	c := &gridCell{g: g}
	c.Truncation = fyne.TextTruncateEllipsis
	c.ExtendBaseWidget(c)
	return c
}

// Tapped selects the cell in the grid. The label underneath handles clicks
// itself (text selection), so without this a left click never reached the
// table: no selected row, no cell view, no detail query, no session to act on.
func (c *gridCell) Tapped(*fyne.PointEvent) {
	if c.g != nil && c.g.table != nil && c.id.Row >= 0 && c.id.Col >= 0 {
		c.g.table.Select(c.id)
	}
}

// TappedSecondary opens the cell menu at the mouse.
func (c *gridCell) TappedSecondary(e *fyne.PointEvent) {
	c.g.showCellMenu(c.id, e.AbsolutePosition)
}

func (g *gridView) showCellMenu(id widget.TableCellID, at fyne.Position) {
	if g.res == nil || id.Row < 0 || id.Row >= len(g.res.Rows) {
		return
	}
	res, row, col := g.res, id.Row, id.Col
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("View record…", func() { g.showRecord(row) }),
	}
	items = append(items, fyne.NewMenuItem("Copy record as CSV", func() {
		var b bytes.Buffer
		if err := res.RowCSV(&b, row); err != nil {
			dialog.ShowError(err, g.u.w)
			return
		}
		g.u.w.Clipboard().SetContent(b.String())
		g.u.setStatus(fmt.Sprintf("Row %d copied as CSV", row+1))
	}))
	// filter on this value
	if col >= 0 && col < len(res.Columns) {
		c := filterCond{col: col, name: res.Columns[col], null: res.IsNull(row, col)}
		if !c.null {
			c.value = res.Rows[row][col]
		}
		items = append(items, fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Show only rows with "+c.label(), func() { g.addCond(c) }))
	}
	// session actions (main grid, a row with a pid)
	if g == g.u.master {
		if pc := pidColumn(res); pc >= 0 && !res.IsNull(row, pc) {
			pid := strings.TrimSpace(res.Cell(row, pc))
			pidNum, _ := strconv.Atoi(pid)
			items = append(items, fyne.NewMenuItemSeparator(),
				fyne.NewMenuItem("Explain query (pid "+pid+")…", func() { g.u.explainSession(pidNum) }),
				fyne.NewMenuItem("Cancel query (pid "+pid+")…", func() {
					g.u.pickSession(row)
					g.u.signalSession(false)
				}),
				fyne.NewMenuItem("Terminate session (pid "+pid+")…", func() {
					g.u.pickSession(row)
					g.u.signalSession(true)
				}))
		}
	}
	widget.NewPopUpMenu(fyne.NewMenu("", items...), g.u.w.Canvas()).ShowAtPosition(at)
}

// showRecord shows one row vertically: column names bold on the left, the
// full values (wrapped, line breaks kept) on the right. Previous/Next walk
// through the rows in the order of the grid.
func (g *gridView) showRecord(row int) {
	res := g.res // this result, even if a newer one arrives meanwhile
	if res == nil || row < 0 || row >= len(res.Rows) {
		return
	}
	title := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	body := container.NewVScroll(widget.NewLabel(""))
	var prev, next *widget.Button
	show := func(r int) {
		row = r
		title.SetText(fmt.Sprintf("Row %s of %s", resultset.Thousands(r+1), resultset.Thousands(len(res.Rows))))
		body.Content = recordForm(res, r)
		body.Refresh()
		body.ScrollToTop()
		if r > 0 {
			prev.Enable()
		} else {
			prev.Disable()
		}
		if r < len(res.Rows)-1 {
			next.Enable()
		} else {
			next.Disable()
		}
	}
	prev = widget.NewButtonWithIcon("Previous", theme.NavigateBackIcon(), func() { show(row - 1) })
	next = widget.NewButtonWithIcon("Next", theme.NavigateNextIcon(), func() { show(row + 1) })
	copyBtn := widget.NewButtonWithIcon("Copy record", theme.ContentCopyIcon(), func() {
		g.u.w.Clipboard().SetContent(recordText(res, row))
		g.u.setStatus(fmt.Sprintf("Row %d copied", row+1))
	})
	var d dialog.Dialog
	closeBtn := widget.NewButton("Close", func() { d.Hide() })
	closeBtn.Importance = widget.HighImportance
	buttons := container.NewHBox(prev, next, layout.NewSpacer(), copyBtn, closeBtn)
	content := container.NewBorder(title, buttons, nil, nil, body)
	name := g.exportName()
	d = dialog.NewCustomWithoutButtons(name, content, g.u.w)
	show(row)
	d.Resize(fyne.NewSize(760, 620))
	d.Show()
}

// recordForm: the fields of one row as a two-column form.
func recordForm(res *resultset.Result, r int) fyne.CanvasObject {
	form := container.New(layout.NewFormLayout())
	for j, col := range res.Columns {
		name := widget.NewLabelWithStyle(col, fyne.TextAlignTrailing, fyne.TextStyle{Bold: true})
		val := widget.NewLabel(res.Cell(r, j))
		val.Wrapping = fyne.TextWrapWord
		if res.IsNull(r, j) {
			val.TextStyle = fyne.TextStyle{Italic: true}
			val.Importance = widget.LowImportance
		}
		form.Add(name)
		form.Add(val)
	}
	return form
}

// recordText: one row as "column: value" lines, for the clipboard.
func recordText(res *resultset.Result, r int) string {
	var b strings.Builder
	for j, col := range res.Columns {
		fmt.Fprintf(&b, "%s: %s\n", col, res.Cell(r, j))
	}
	return b.String()
}
