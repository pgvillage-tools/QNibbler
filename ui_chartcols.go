package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/chart"
	"QNibbler/internal/resultset"
	"QNibbler/internal/sqlfmt"
	"QNibbler/internal/sqlguard"
)

// chartCols is the Chart row of the edit dialog: the chart type and the
// column dropdowns (labels and values; for a heatmap rows, columns and values).
// With chart "none" the dropdowns are empty and disabled; choosing a chart
// fills them (labels: first column, values: first numeric column). The column
// names follow the SQL (see describeColumns).
type chartCols struct {
	graph, lab, col, val *widget.Select
	layout               *widget.Select    // heatmap: Long or Wide
	color                *widget.Select    // bar, line, heatmap: the palette colour
	swatch               *canvas.Rectangle // the chosen colour
	labTxt, colTxt       *widget.Label     // "labels from"/"rows from", "columns from"
	valTxt               *widget.Label     // "values from" (hidden for a wide heatmap)
	names                []string          // nil: not known
	kinds                []resultset.Kind
}

func newChartCols(names []string, kinds []resultset.Kind, graph string, labCol, colCol, valCol int, colorName, layout string) *chartCols {
	c := &chartCols{names: names, kinds: kinds}
	c.swatch = newSwatch()
	c.color = widget.NewSelect(colorChoices(), func(s string) {
		c.swatch.FillColor = chart.ColorByName(s)
		c.swatch.Refresh()
	})
	c.color.SetSelected(colorChoice(colorName))
	c.lab = widget.NewSelect(columnOptions(names, labCol), nil)
	c.col = widget.NewSelect(columnOptions(names, colCol), nil)
	c.val = widget.NewSelect(columnOptions(names, valCol), nil)
	c.labTxt = widget.NewLabel("labels from")
	c.colTxt = widget.NewLabel("columns from")
	c.valTxt = widget.NewLabel("values from")
	c.layout = widget.NewSelect([]string{layoutLong, layoutWide}, nil)
	if layout == layoutWide {
		c.layout.SetSelected(layoutWide)
	} else {
		c.layout.SetSelected(layoutLong)
	}
	c.graph = widget.NewSelect([]string{"none", "bar", "line", "pie", "heatmap"}, nil)
	if graph == "" {
		graph = "none"
	}
	c.graph.SetSelected(graph)
	if graph == "none" {
		c.off()
	} else {
		c.lab.SetSelectedIndex(max(labCol, 0))
		c.val.SetSelectedIndex(max(valCol, 0))
		if graph == "heatmap" {
			c.col.SetSelectedIndex(max(colCol, 0))
		}
	}
	c.showCol(graph)
	c.graph.OnChanged = c.onGraph
	c.layout.OnChanged = func(string) { c.showCol(c.graph.Selected) }
	return c
}

// row is the Chart row of the form.
func (c *chartCols) row() fyne.CanvasObject {
	return container.NewHBox(c.graph, c.layout, c.labTxt, c.lab, c.colTxt, c.col, c.valTxt, c.val,
		container.NewCenter(c.swatch), c.color)
}

// showCol shows the columns choice for a heatmap only.
func (c *chartCols) showCol(graph string) {
	if graph == "bar" || graph == "line" || graph == "heatmap" {
		c.color.Show()
		c.swatch.Show()
	} else {
		c.color.Hide()
		c.swatch.Hide()
	}
	switch {
	case graph == "heatmap" && c.layout.Selected == layoutWide:
		// wide: rows from one column, every number column is a column
		c.layout.Show()
		c.labTxt.SetText("rows from")
		c.colTxt.Hide()
		c.col.Hide()
		c.valTxt.Hide()
		c.val.Hide()
	case graph == "heatmap":
		c.layout.Show()
		c.labTxt.SetText("rows from")
		c.colTxt.Show()
		c.col.Show()
		c.valTxt.Show()
		c.val.Show()
	default:
		c.layout.Hide()
		c.labTxt.SetText("labels from")
		c.colTxt.Hide()
		c.col.Hide()
		c.valTxt.Show()
		c.val.Show()
	}
}

func (c *chartCols) off() {
	c.lab.ClearSelected()
	c.col.ClearSelected()
	c.val.ClearSelected()
	c.lab.Disable()
	c.col.Disable()
	c.val.Disable()
}

func (c *chartCols) onGraph(sel string) {
	c.showCol(sel)
	if sel == "none" || sel == "" {
		c.off()
		return
	}
	c.lab.Enable()
	c.col.Enable()
	c.val.Enable()
	if sel == "heatmap" {
		if c.col.SelectedIndex() < 0 {
			l, col, v := c.heatDefaults()
			c.lab.SetSelectedIndex(l)
			c.col.SetSelectedIndex(col)
			c.val.SetSelectedIndex(v)
		}
		return
	}
	if c.lab.SelectedIndex() < 0 || c.val.SelectedIndex() < 0 {
		l, v := c.defaults()
		c.lab.SetSelectedIndex(l)
		c.val.SetSelectedIndex(v)
	}
}

// heatDefaults: rows from the first column, columns from the second, values
// from the first numeric column after those (the last column otherwise).
func (c *chartCols) heatDefaults() (rows, cols, value int) {
	if c.names == nil {
		return 0, 1, 2
	}
	num := make([]bool, len(c.names))
	for i, k := range c.kinds {
		if i < len(num) {
			num[i] = k == resultset.KindNumber
		}
	}
	r, co, v := heatDefaults(num)
	return r, co, max(v, 0)
}

// defaults: labels from the first column, values from the first numeric
// column (the last column when the kinds are unknown).
func (c *chartCols) defaults() (label, value int) {
	for i, k := range c.kinds {
		if k == resultset.KindNumber && i != 0 {
			return 0, i
		}
	}
	if len(c.names) > 1 {
		return 0, len(c.names) - 1
	}
	if c.names == nil {
		return 0, 1
	}
	return 0, 0
}

// chosenColor: the colour name to store ("" for blue or a pie).
func (c *chartCols) chosenColor() string {
	if c.graph.Selected == "pie" {
		return ""
	}
	return colorToStore(c.color.Selected)
}

// chosen: the selected columns (0 when none); col is 0 unless it is a heatmap
// in the long form, and a wide heatmap has only its rows column.
func (c *chartCols) chosen() (label, col, value int) {
	label = max(c.lab.SelectedIndex(), 0)
	if c.graph.Selected == "heatmap" && c.layout.Selected == layoutWide {
		return label, 0, 0
	}
	if c.graph.Selected == "heatmap" {
		col = max(c.col.SelectedIndex(), 0)
	}
	return label, col, max(c.val.SelectedIndex(), 0)
}

// setColumns updates the dropdowns for new column names, keeping the choice.
func (c *chartCols) setColumns(names []string, kinds []resultset.Kind) {
	c.names, c.kinds = names, kinds
	for _, s := range []*widget.Select{c.lab, c.col, c.val} {
		idx := s.SelectedIndex()
		s.Options = columnOptions(names, idx)
		if idx >= 0 {
			s.SetSelectedIndex(idx)
		}
		s.Refresh()
	}
}

// columnOptions: "0 · name" when the columns are known, else just numbers. A
// chosen column the query does not have shows as "(not in the result)".
func columnOptions(cols []string, selected int) []string {
	n := 10
	if cols != nil {
		n = len(cols)
	}
	n = max(n, selected+1)
	opts := make([]string, n)
	for i := range opts {
		switch {
		case cols == nil:
			opts[i] = strconv.Itoa(i)
		case i < len(cols):
			opts[i] = fmt.Sprintf("%d · %s", i, cols[i])
		default:
			opts[i] = fmt.Sprintf("%d · (not in the result)", i)
		}
	}
	return opts
}

// resultColumnsFor: the columns of the result in the Data tab when it came
// from this SQL (nil otherwise).
func (u *appUI) resultColumnsFor(sql string) ([]string, []resultset.Kind) {
	if u.master == nil || !u.master.res.HasColumns() || strings.TrimSpace(sql) == "" || !sqlfmt.Same(u.master.sql, sql) {
		return nil, nil
	}
	return u.master.res.Columns, u.master.res.Kinds
}

// describeColumns finds the result columns of sql and calls done with them on
// the UI goroutine (nil when unknown). Connected, the server describes the
// statement without running it; otherwise (or when that fails) the names are
// read from the SELECT list.
func (u *appUI) describeColumns(sql string, done func([]string, []resultset.Kind)) {
	sess := u.sess
	if !u.connected() || !sqlguard.IsSingleRead(sql) {
		sess = nil
	}
	go func() {
		var names []string
		var kinds []resultset.Kind
		if sess != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			n, k, err := sess.Columns(ctx, sqlguard.TrimTrailingSemicolons(sql))
			cancel()
			if err == nil && len(n) > 0 {
				names, kinds = n, k
			}
		}
		if names == nil {
			names, _ = sqlfmt.SelectColumns(sql)
		}
		fyne.Do(func() { done(names, kinds) })
	}()
}
