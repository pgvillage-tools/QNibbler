package chart

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Heatmap limits: beyond these the grid is no longer readable.
const (
	MaxHeatCols = 50
	MaxHeatRows = 100
)

// Heat is the grid of a heatmap: rows × columns, each cell a value or empty.
type Heat struct {
	Rows, Cols []string
	Cells      [][]float64 // [row][col]; NaN: the result has no value for it
	Min, Max   float64     // over the cells with a value
	Filled     int         // cells with a value
	Summed     bool        // a row/column pair came more than once: the values were added up
}

// Value gives the cell and whether it has a value.
func (h *Heat) Value(r, c int) (float64, bool) {
	v := h.Cells[r][c]
	return v, !math.IsNaN(v)
}

// Share is where v lies between Min and Max (0..1); 1 when all values are equal.
func (h *Heat) Share(v float64) float64 {
	if h.Max <= h.Min {
		return 1
	}
	return (v - h.Min) / (h.Max - h.Min)
}

// BuildHeat makes the grid from three equally long lists: the row label, the
// column label and the value of every result row. Rows and columns keep the
// order in which they first appear (the query's order by); labels that are all
// numbers (hours, days of the month) are sorted as numbers.
func BuildHeat(rows, cols []string, vals []float64) (*Heat, error) {
	if len(rows) != len(cols) || len(rows) != len(vals) {
		return nil, fmt.Errorf("heatmap: %d rows, %d columns, %d values", len(rows), len(cols), len(vals))
	}
	h := &Heat{Rows: distinct(rows), Cols: distinct(cols)}
	if len(h.Rows) == 0 {
		return nil, fmt.Errorf("No rows with a value to show.")
	}
	if len(h.Cols) > MaxHeatCols {
		return nil, fmt.Errorf("The heatmap columns have %d different values; at most %d fit. Swap rows and columns, or group the values in the query.", len(h.Cols), MaxHeatCols)
	}
	if len(h.Rows) > MaxHeatRows {
		return nil, fmt.Errorf("The heatmap rows have %d different values; at most %d fit. Group the values in the query, or limit them.", len(h.Rows), MaxHeatRows)
	}
	ri, ci := index(h.Rows), index(h.Cols)
	h.Cells = make([][]float64, len(h.Rows))
	for r := range h.Cells {
		h.Cells[r] = make([]float64, len(h.Cols))
		for c := range h.Cells[r] {
			h.Cells[r][c] = math.NaN()
		}
	}
	for i := range vals {
		r, c := ri[rows[i]], ci[cols[i]]
		if old := h.Cells[r][c]; !math.IsNaN(old) {
			h.Cells[r][c] = old + vals[i]
			h.Summed = true
		} else {
			h.Cells[r][c] = vals[i]
		}
	}
	h.Min, h.Max = math.Inf(1), math.Inf(-1)
	for _, row := range h.Cells {
		for _, v := range row {
			if math.IsNaN(v) {
				continue
			}
			h.Filled++
			h.Min = math.Min(h.Min, v)
			h.Max = math.Max(h.Max, v)
		}
	}
	return h, nil
}

// distinct keeps the first appearance of every label; all-numeric labels are
// sorted as numbers.
func distinct(labels []string) []string {
	seen := map[string]bool{}
	var out []string
	numeric := true
	for _, l := range labels {
		if seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
		if _, err := strconv.ParseFloat(strings.TrimSpace(l), 64); err != nil {
			numeric = false
		}
	}
	if numeric {
		sort.SliceStable(out, func(i, j int) bool {
			a, _ := strconv.ParseFloat(strings.TrimSpace(out[i]), 64)
			b, _ := strconv.ParseFloat(strings.TrimSpace(out[j]), 64)
			return a < b
		})
	}
	return out
}

func index(labels []string) map[string]int {
	m := make(map[string]int, len(labels))
	for i, l := range labels {
		m[l] = i
	}
	return m
}

// HeatColor is the colour of a cell at share t (0..1): the chart colour base
// from nearly transparent (low) to full (high), so it works on light and dark
// backgrounds alike.
func HeatColor(base color.NRGBA, t float64) color.NRGBA {
	c := base
	t = math.Max(0, math.Min(1, t))
	c.A = uint8(30 + t*225)
	return c
}

// HeatDark reports whether a cell at share t is dark enough for white text.
func HeatDark(t float64) bool { return t >= 0.55 }
