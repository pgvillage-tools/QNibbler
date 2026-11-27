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

// The filter bar above a grid narrows the rows already loaded; the query is
// not changed or run again. A text box keeps the rows where any column
// contains the text (not case-sensitive); right-click > Show only rows with
// adds a condition on one column, shown next to the box. Conditions on the
// same column combine with OR (auth_method = trust or peer), conditions on
// different columns with AND.
// The grid, the chart, Export and View record all use the filtered rows.

type filterCond struct {
	col     int
	name    string // column name, to reapply after a refresh
	value   string
	null    bool // the value is NULL
	exclude bool // hide the matching rows instead (not in the menu yet, see TODO.md)
	off     bool // switched off with its checkbox: kept, but not applied
}

func (c filterCond) label() string {
	switch {
	case c.null && c.exclude:
		return c.name + " is not NULL"
	case c.null:
		return c.name + " is NULL"
	case c.exclude:
		return c.name + " ≠ " + preview(oneLine(c.value), 30)
	}
	return c.name + " = " + preview(oneLine(c.value), 30)
}

func (c filterCond) match(r *resultset.Result, i int) bool {
	var hit bool
	if c.null {
		hit = r.IsNull(i, c.col)
	} else {
		hit = !r.IsNull(i, c.col) && c.col < len(r.Rows[i]) && r.Rows[i][c.col] == c.value
	}
	return hit != c.exclude
}

// activeConds: the conditions that are switched on.
func (g *gridView) activeConds() []filterCond {
	var on []filterCond
	for _, c := range g.conds {
		if !c.off {
			on = append(on, c)
		}
	}
	return on
}

// newFilterBar builds the bar; it is hidden while there are no rows.
func (g *gridView) newFilterBar() fyne.CanvasObject {
	g.filterEntry = widget.NewEntry()
	g.filterEntry.SetPlaceHolder("Filter rows… (text in any column; right-click a cell for more)")
	g.filterEntry.OnChanged = func(text string) {
		if g.suppressFilter {
			return
		}
		g.filterText = text
		g.filterChanged()
	}
	g.chips = container.NewHBox()
	g.clearFilterBtn = widget.NewButtonWithIcon("Clear filter", theme.ContentClearIcon(), func() {
		g.resetFilter()
		g.filterChanged()
	})
	g.clearFilterBtn.Importance = widget.LowImportance
	g.clearFilterBtn.Hide()
	icon := widget.NewIcon(theme.SearchIcon())
	g.filterBar = container.NewBorder(nil, nil, icon, container.NewHBox(g.chips, g.clearFilterBtn), g.filterEntry)
	g.filterBar.Hide()
	return g.filterBar
}

func (g *gridView) filtered() bool {
	return strings.TrimSpace(g.filterText) != "" || len(g.activeConds()) > 0
}

// resetFilter empties the filter without redrawing.
func (g *gridView) resetFilter() {
	g.filterText, g.conds = "", nil
	g.suppressFilter = true
	g.filterEntry.SetText("")
	g.suppressFilter = false
	g.updateChips()
}

// applyFilter sets g.res to the rows of g.full that pass the filter.
func (g *gridView) applyFilter() {
	full := g.full
	if full == nil || !g.filtered() {
		g.res = full
		return
	}
	text := strings.ToLower(strings.TrimSpace(g.filterText))
	keep := condsMatcher(g.activeConds())
	g.res = full.Subset(func(i int) bool {
		if !keep(full, i) {
			return false
		}
		if text == "" {
			return true
		}
		for j := range full.Columns {
			if strings.Contains(strings.ToLower(full.Cell(i, j)), text) {
				return true
			}
		}
		return false
	})
}

// condsMatcher: a row passes when, for every column with "show only"
// conditions, one of them matches (OR within a column, AND between columns),
// and no "hide" condition removes it.
func condsMatcher(conds []filterCond) func(r *resultset.Result, i int) bool {
	var order []int
	byCol := map[int][]filterCond{}
	var hides []filterCond
	for _, c := range conds {
		if c.exclude {
			hides = append(hides, c)
			continue
		}
		if _, seen := byCol[c.col]; !seen {
			order = append(order, c.col)
		}
		byCol[c.col] = append(byCol[c.col], c)
	}
	return func(r *resultset.Result, i int) bool {
		for _, h := range hides {
			if !h.match(r, i) {
				return false
			}
		}
		for _, col := range order {
			any := false
			for _, c := range byCol[col] {
				if c.match(r, i) {
					any = true
					break
				}
			}
			if !any {
				return false
			}
		}
		return true
	}
}

// filterChanged redraws the grid after the filter changed.
func (g *gridView) filterChanged() {
	g.applyFilter()
	g.cellText = ""
	g.cell.SetText("")
	g.table.UnselectAll()
	g.table.Refresh()
	g.table.ScrollToTop()
	g.updateChips()
	g.updateMessage()
	if g.onSorted != nil {
		g.onSorted() // the chart follows the rows shown
	}
	if g.filtered() {
		g.u.setStatus(fmt.Sprintf("Filter: %s of %s rows", resultset.Thousands(len(g.res.Rows)), resultset.Thousands(len(g.full.Rows))))
	}
}

// addCond adds a condition from the cell menu (once; an existing one that
// was switched off is switched on again).
func (g *gridView) addCond(c filterCond) {
	for i, have := range g.conds {
		have.off = false
		if have == c {
			g.conds[i].off = false
			g.filterChanged()
			return
		}
	}
	g.conds = append(g.conds, c)
	g.filterChanged()
}

func (g *gridView) updateChips() {
	g.chips.RemoveAll()
	for i, c := range g.conds {
		i := i
		// the checkbox switches the condition on and off; the bin removes it
		chk := widget.NewCheck(c.label(), nil)
		chk.SetChecked(!c.off)
		chk.OnChanged = func(on bool) {
			if i < len(g.conds) {
				g.conds[i].off = !on
				g.filterChanged()
			}
		}
		del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			if i < len(g.conds) {
				g.conds = append(g.conds[:i:i], g.conds[i+1:]...)
				g.filterChanged()
			}
		})
		del.Importance = widget.LowImportance
		g.chips.Add(container.NewHBox(chk, del))
	}
	g.chips.Refresh()
	if g.filtered() || len(g.conds) > 0 {
		g.clearFilterBtn.Show()
	} else {
		g.clearFilterBtn.Hide()
	}
	if g.full != nil && len(g.full.Rows) > 0 {
		g.filterBar.Show()
	} else {
		g.filterBar.Hide()
	}
}

// remapConds points the conditions at the columns of a new result with the
// same column names (after a refresh); conditions on missing columns go.
func (g *gridView) remapConds() {
	var keep []filterCond
	for _, c := range g.conds {
		for j, name := range g.full.Columns {
			if name == c.name {
				c.col = j
				keep = append(keep, c)
				break
			}
		}
	}
	g.conds = keep
}

// updateMessage sets the line above the grid for the current result.
func (g *gridView) updateMessage() {
	full := g.full
	switch {
	case full == nil:
		return
	case !full.HasColumns():
		g.setMessage("Statement done: "+full.Tag, false)
	case len(full.Rows) == 0:
		g.setMessage("The query returned no rows.", false)
	case g.filtered():
		msg := fmt.Sprintf("%s of %s rows (filtered)", resultset.Thousands(len(g.res.Rows)), resultset.Thousands(len(full.Rows)))
		if full.Truncated() {
			msg += fmt.Sprintf("; only the first %s of %s rows were loaded", resultset.Thousands(len(full.Rows)), resultset.Thousands(full.TotalRows))
		}
		g.setMessage(msg, false)
	case full.Truncated():
		g.setMessage(fmt.Sprintf("Showing the first %s of %s rows. Raise the row limit in File > Settings to see more.",
			resultset.Thousands(len(full.Rows)), resultset.Thousands(full.TotalRows)), false)
	default:
		g.setMessage("", false)
	}
}
