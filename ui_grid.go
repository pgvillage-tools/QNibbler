package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/resultset"
)

// gridView is one result grid with its message line above it and the value
// of the clicked cell below it. The Data tab has two: the master (every
// query) and the detail (for queries with a detail query).
type gridView struct {
	u        *appUI
	full     *resultset.Result // the result as loaded
	res      *resultset.Result // the rows shown: full, or the filtered subset
	sql      string
	numCols  []bool
	sortCol  int
	sortDesc bool
	cellText string

	title *widget.Label // nil for the master
	msg   *widget.Label
	cell  *widget.Label
	table *widget.Table
	box   fyne.CanvasObject

	// filter bar (ui_filter.go)
	filterBar      *fyne.Container
	filterEntry    *widget.Entry
	chips          *fyne.Container
	clearFilterBtn *widget.Button
	filterText     string
	conds          []filterCond
	suppressFilter bool

	onRow    func(row int) // a cell of a row was clicked
	onSorted func()        // the rows were sorted
}

// extra objects (e.g. the session buttons) go left of the copy buttons.
func newGridView(u *appUI, withTitle bool, placeholder string, extra ...fyne.CanvasObject) *gridView {
	g := &gridView{u: u, sortCol: -1}
	g.msg = widget.NewLabel(placeholder)
	g.msg.Wrapping = fyne.TextWrapWord
	g.cell = widget.NewLabel("")
	g.cell.Truncation = fyne.TextTruncateEllipsis
	g.table = g.newTable()
	copyCell := widget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() {
		if g.cellText != "" {
			u.w.Clipboard().SetContent(g.cellText)
			u.setStatus("Cell value copied")
		}
	})
	exportBtn := g.newExportButton()
	top := container.NewVBox(g.msg, g.newFilterBar())
	if withTitle {
		g.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		g.title.Truncation = fyne.TextTruncateEllipsis
		top = container.NewVBox(g.title, g.msg, g.filterBar)
	}
	bottom := container.NewBorder(nil, nil, nil, container.NewHBox(append(extra, copyCell, exportBtn)...), g.cell)
	g.box = container.NewBorder(top, bottom, nil, nil, g.table)
	g.setMessage(placeholder, false)
	return g
}

// setMessage shows a line above the grid (danger = an error); an empty
// message hides the line, so the grid starts right below the tabs or title.
func (g *gridView) setMessage(text string, danger bool) {
	g.msg.Importance = widget.MediumImportance
	if danger {
		g.msg.Importance = widget.DangerImportance
	}
	g.msg.SetText(text)
	if text == "" {
		g.msg.Hide()
	} else {
		g.msg.Show()
	}
	g.msg.Refresh()
}

// clear empties the grid and shows a message.
func (g *gridView) clear(text string) {
	g.full, g.res, g.sql, g.numCols = nil, nil, "", nil
	g.sortCol, g.sortDesc, g.cellText = -1, false, ""
	g.resetFilter()
	g.cell.SetText("")
	g.table.UnselectAll()
	g.table.Refresh()
	g.setMessage(text, false)
}

// setResult shows a new result. The filter stays when the same query runs
// again with the same columns; otherwise it is cleared.
func (g *gridView) setResult(sql string, res *resultset.Result) {
	same := g.full != nil && g.sql == sql && sameColumns(g.full, res)
	g.full, g.sql = res, sql
	if !same {
		g.resetFilter()
	}
	g.applyFilter()
	g.sortCol, g.sortDesc = -1, false
	g.numCols = make([]bool, len(res.Columns))
	for j := range res.Columns {
		g.numCols[j] = res.NumericColumn(j)
	}
	g.cellText = ""
	g.cell.SetText("")
	g.table.UnselectAll()
	g.sizeColumns()
	g.table.Refresh()
	g.table.ScrollToTop()
	g.table.ScrollToLeading()
	g.updateChips()
	g.updateMessage()
}

func sameColumns(a, b *resultset.Result) bool {
	return a != nil && b != nil && strings.Join(a.Columns, "\x00") == strings.Join(b.Columns, "\x00")
}

// refreshResult puts a newer result of the same query in place, keeping the
// sort order, column widths, scroll position and selected cell. It reports
// false (and changes nothing) when the columns differ.
func (g *gridView) refreshResult(res *resultset.Result) bool {
	if !sameColumns(g.full, res) {
		return false
	}
	if g.sortCol >= 0 && g.sortCol < len(res.Columns) {
		res.SortBy(g.sortCol, g.sortDesc)
	}
	g.full = res
	g.remapConds()
	g.applyFilter()
	g.numCols = make([]bool, len(res.Columns))
	for j := range res.Columns {
		g.numCols[j] = res.NumericColumn(j)
	}
	g.table.Refresh()
	g.updateChips()
	g.updateMessage()
	return true
}

// sizeColumns fits each column to its header and the first 300 values.
func (g *gridView) sizeColumns() {
	res := g.full
	if !res.HasColumns() {
		return
	}
	size := fyne.CurrentApp().Settings().Theme().Size(theme.SizeNameText)
	maxW := float32(480)
	if len(res.Columns) == 1 {
		maxW = 1400 // EXPLAIN plans and other single-column text
	}
	for j, name := range res.Columns {
		w := fyne.MeasureText(name+" ▲", size, fyne.TextStyle{Bold: true}).Width
		for i := 0; i < len(res.Rows) && i < 300; i++ {
			if cw := fyne.MeasureText(res.Cell(i, j), size, fyne.TextStyle{}).Width; cw > w {
				w = cw
			}
		}
		w += 24
		if w < 60 {
			w = 60
		}
		if w > maxW {
			w = maxW
		}
		g.table.SetColumnWidth(j, w)
	}
}

// newTable makes the table with a clickable (sorting) header row.
func (g *gridView) newTable() *widget.Table {
	t := widget.NewTable(
		func() (int, int) {
			if !g.res.HasColumns() {
				return 0, 0
			}
			return len(g.res.Rows), len(g.res.Columns)
		},
		func() fyne.CanvasObject { return newGridCell(g) },
		func(id widget.TableCellID, o fyne.CanvasObject) {
			c := o.(*gridCell)
			c.id = id
			l := &c.Label
			res := g.res
			if res == nil {
				l.SetText("")
				return
			}
			null := res.IsNull(id.Row, id.Col)
			l.TextStyle = fyne.TextStyle{Italic: null}
			l.Importance = widget.MediumImportance
			if null {
				l.Importance = widget.LowImportance
			}
			l.Alignment = fyne.TextAlignLeading
			if id.Col < len(g.numCols) && g.numCols[id.Col] {
				l.Alignment = fyne.TextAlignTrailing
			}
			l.SetText(strings.ReplaceAll(res.Cell(id.Row, id.Col), "\n", " ⏎ "))
		},
	)
	t.ShowHeaderRow = true
	t.CreateHeader = func() fyne.CanvasObject {
		b := widget.NewButton("", nil)
		b.Importance = widget.LowImportance
		b.Alignment = widget.ButtonAlignLeading
		return b
	}
	t.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		b := o.(*widget.Button)
		col := id.Col
		if !g.res.HasColumns() || col < 0 || col >= len(g.res.Columns) {
			b.SetText("")
			b.OnTapped = nil
			return
		}
		text := g.res.Columns[col]
		if col == g.sortCol {
			if g.sortDesc {
				text += " ▼"
			} else {
				text += " ▲"
			}
		}
		b.SetText(text)
		b.OnTapped = func() { g.sortBy(col) }
	}
	t.OnSelected = func(id widget.TableCellID) {
		if g.res == nil || id.Row < 0 || id.Col < 0 || id.Row >= len(g.res.Rows) {
			return
		}
		g.cellText = g.res.Cell(id.Row, id.Col)
		g.cell.SetText(fmt.Sprintf("%s (row %d): %s", g.res.Columns[id.Col], id.Row+1, oneLine(g.cellText)))
		if g.onRow != nil {
			g.onRow(id.Row)
		}
	}
	return t
}

func (g *gridView) sortBy(col int) {
	if g.full == nil {
		return
	}
	if g.sortCol == col {
		g.sortDesc = !g.sortDesc
	} else {
		g.sortCol, g.sortDesc = col, false
	}
	g.full.SortBy(col, g.sortDesc)
	g.applyFilter() // keeps the new order
	g.table.UnselectAll()
	g.table.Refresh()
	dir := "ascending"
	if g.sortDesc {
		dir = "descending"
	}
	g.u.setStatus(fmt.Sprintf("Sorted on %s, %s", g.res.Columns[col], dir))
	if g.onSorted != nil {
		g.onSorted()
	}
}

// row gives the values of a row, for a detail query.
func (g *gridView) row(i int) (values []string, nulls []bool, ok bool) {
	if g.res == nil || i < 0 || i >= len(g.res.Rows) {
		return nil, nil, false
	}
	return g.res.Rows[i], g.res.Nulls[i], true
}
