package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/resultset"
	"QNibbler/internal/sqlfmt"
	"QNibbler/internal/sqlguard"
)

// chartCols is the Chart row of the edit dialog: the chart type and the two
// column dropdowns. With chart "none" the dropdowns are empty and disabled;
// choosing a chart fills them (labels: first column, values: first numeric
// column). The column names follow the SQL (see describeColumns).
type chartCols struct {
	graph, lab, val *widget.Select
	names           []string // nil: not known
	kinds           []resultset.Kind
}

func newChartCols(names []string, kinds []resultset.Kind, graph string, labCol, valCol int) *chartCols {
	c := &chartCols{names: names, kinds: kinds}
	c.lab = widget.NewSelect(columnOptions(names, labCol), nil)
	c.val = widget.NewSelect(columnOptions(names, valCol), nil)
	c.graph = widget.NewSelect([]string{"none", "bar", "line", "pie"}, nil)
	if graph == "" {
		graph = "none"
	}
	c.graph.SetSelected(graph)
	if graph == "none" {
		c.off()
	} else {
		c.lab.SetSelectedIndex(max(labCol, 0))
		c.val.SetSelectedIndex(max(valCol, 0))
	}
	c.graph.OnChanged = c.onGraph
	return c
}

func (c *chartCols) off() {
	c.lab.ClearSelected()
	c.val.ClearSelected()
	c.lab.Disable()
	c.val.Disable()
}

func (c *chartCols) onGraph(sel string) {
	if sel == "none" || sel == "" {
		c.off()
		return
	}
	c.lab.Enable()
	c.val.Enable()
	if c.lab.SelectedIndex() < 0 || c.val.SelectedIndex() < 0 {
		l, v := c.defaults()
		c.lab.SetSelectedIndex(l)
		c.val.SetSelectedIndex(v)
	}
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

// chosen: the selected columns (0 when none).
func (c *chartCols) chosen() (label, value int) {
	return max(c.lab.SelectedIndex(), 0), max(c.val.SelectedIndex(), 0)
}

// setColumns updates the dropdowns for new column names, keeping the choice.
func (c *chartCols) setColumns(names []string, kinds []resultset.Kind) {
	c.names, c.kinds = names, kinds
	for _, s := range []*widget.Select{c.lab, c.val} {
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
