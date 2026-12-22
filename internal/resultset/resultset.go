// Package resultset holds the outcome of one SQL statement as text, the way
// psql shows it. It knows nothing about the database driver or the GUI, so the
// grid, the charts, the CSV export and the HTML report all share it.
package resultset

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// NullText is what a NULL looks like in the grid and the report.
const NullText = "NULL"

// Result is one result set.
type Result struct {
	Columns   []string
	Kinds     []Kind     // per column, from its type (may be empty: all text)
	Rows      [][]string // cell text; "" for NULL (see Nulls)
	Nulls     [][]bool   // same shape as Rows
	TotalRows int        // rows the server sent; more than len(Rows) when truncated
	Tag       string     // command tag, e.g. "SELECT 12" or "UPDATE 3"
	Duration  time.Duration
}

// Truncated reports whether rows were left out because of the row limit.
func (r *Result) Truncated() bool { return r != nil && r.TotalRows > len(r.Rows) }

// HasColumns: false for statements that return no rows (UPDATE, SET, ...).
func (r *Result) HasColumns() bool { return r != nil && len(r.Columns) > 0 }

// IsNull reports whether a cell is NULL.
func (r *Result) IsNull(row, col int) bool {
	if row < 0 || row >= len(r.Nulls) || col < 0 || col >= len(r.Nulls[row]) {
		return false
	}
	return r.Nulls[row][col]
}

// Cell gives the display text of a cell ("NULL" for NULL, "" when out of range).
func (r *Result) Cell(row, col int) string {
	if row < 0 || row >= len(r.Rows) || col < 0 || col >= len(r.Rows[row]) {
		return ""
	}
	if r.IsNull(row, col) {
		return NullText
	}
	return r.Rows[row][col]
}

// AddRow appends a row; nil values are NULL.
func (r *Result) AddRow(values []*string) {
	row := make([]string, len(values))
	nulls := make([]bool, len(values))
	for i, v := range values {
		if v == nil {
			nulls[i] = true
		} else {
			row[i] = *v
		}
	}
	r.Rows = append(r.Rows, row)
	r.Nulls = append(r.Nulls, nulls)
	r.TotalRows++
}

// Summary is a one-line description for the status bar.
func (r *Result) Summary() string {
	if r == nil {
		return ""
	}
	d := FormatDuration(r.Duration)
	if !r.HasColumns() {
		if r.Tag == "" {
			return "Done in " + d
		}
		return r.Tag + " in " + d
	}
	if r.Truncated() {
		return fmt.Sprintf("Showing %s of %s rows (row limit) in %s",
			Thousands(len(r.Rows)), Thousands(r.TotalRows), d)
	}
	if r.TotalRows == 1 {
		return "1 row in " + d
	}
	return Thousands(r.TotalRows) + " rows in " + d
}

// NumericColumn reports whether every non-NULL cell of a column is a number
// (and there is at least one). Used for right-aligning and for charts.
func (r *Result) NumericColumn(col int) bool {
	seen := false
	for i := range r.Rows {
		if r.IsNull(i, col) || col >= len(r.Rows[i]) {
			continue
		}
		if _, ok := ParseNumber(r.Rows[i][col]); !ok {
			return false
		}
		seen = true
	}
	return seen
}

// ParseNumber reads a number the way PostgreSQL prints it ("12", "-3.5",
// "1e+06", "99.5%" is accepted too, as are surrounding spaces).
func ParseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// WideHeat reads a result in the wide form for a heatmap: the label column
// gives the rows, and every number column (see NumericColumn) other than the
// label column is a heatmap column, in the order of the query. Text columns
// are left out. vals[i][j] is NaN where row i has no number in column j (a
// NULL). A NULL label reads as "(null)".
func (r *Result) WideHeat(labelCol int) (rows, cols []string, vals [][]float64) {
	if r == nil || labelCol < 0 || labelCol >= len(r.Columns) {
		return nil, nil, nil
	}
	var idx []int
	for j, name := range r.Columns {
		if j != labelCol && r.NumericColumn(j) {
			idx = append(idx, j)
			cols = append(cols, name)
		}
	}
	for i := range r.Rows {
		label := "(null)"
		if !r.IsNull(i, labelCol) {
			label = r.Cell(i, labelCol)
		}
		row := make([]float64, len(idx))
		for k, j := range idx {
			row[k] = math.NaN()
			if !r.IsNull(i, j) {
				if v, ok := ParseNumber(r.Cell(i, j)); ok {
					row[k] = v
				}
			}
		}
		rows = append(rows, label)
		vals = append(vals, row)
	}
	return rows, cols, vals
}

// Series picks a label column and a numeric value column for a chart. Rows
// with a NULL or non-numeric value are skipped. It fails when a column does not
// exist or no row has a usable value.
func (r *Result) Series(labelCol, valueCol int) (labels []string, values []float64, err error) {
	if r == nil || !r.HasColumns() {
		return nil, nil, fmt.Errorf("no result to chart")
	}
	n := len(r.Columns)
	if labelCol < 0 || labelCol >= n {
		return nil, nil, fmt.Errorf("label column %d does not exist (the result has columns 0..%d)", labelCol, n-1)
	}
	if valueCol < 0 || valueCol >= n {
		return nil, nil, fmt.Errorf("value column %d does not exist (the result has columns 0..%d)", valueCol, n-1)
	}
	for i := range r.Rows {
		if r.IsNull(i, valueCol) {
			continue
		}
		v, ok := ParseNumber(r.Cell(i, valueCol))
		if !ok {
			continue
		}
		label := strings.TrimSpace(r.Cell(i, labelCol))
		switch {
		case r.IsNull(i, labelCol):
			label = "(null)"
		case label == "":
			label = "(empty)"
		}
		labels = append(labels, label)
		values = append(values, v)
	}
	if len(values) == 0 {
		return nil, nil, fmt.Errorf("column %q has no numeric values to chart", r.Columns[valueCol])
	}
	return labels, values, nil
}

// WriteCSV writes the result as CSV with a header line; NULL becomes an empty field.
func (r *Result) WriteCSV(w io.Writer) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(r.Columns); err != nil {
		return err
	}
	for i, row := range r.Rows {
		out := make([]string, len(row))
		for j := range row {
			if !r.IsNull(i, j) {
				out[j] = row[j]
			}
		}
		if err := cw.Write(out); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// FormatDuration: "0.4 ms", "12 ms", "1.23 s", "2m05s".
func FormatDuration(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.2f s", d.Seconds())
	default:
		m := int(d.Minutes())
		s := int(d.Seconds()) - 60*m
		return fmt.Sprintf("%dm%02ds", m, s)
	}
}

// Thousands formats 1234567 as "1,234,567".
func Thousands(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// SortBy sorts the rows on a column: numerically when the whole column is
// numeric, otherwise as text (case-insensitive). NULLs go last either way.
// The sort is stable, so sorting on two columns in turn works as expected.
func (r *Result) SortBy(col int, descending bool) {
	if r == nil || col < 0 || col >= len(r.Columns) {
		return
	}
	numeric := r.NumericColumn(col)
	idx := make([]int, len(r.Rows))
	for i := range idx {
		idx[i] = i
	}
	less := func(a, b int) bool {
		na, nb := r.IsNull(a, col), r.IsNull(b, col)
		if na || nb {
			return !na && nb // NULLs last
		}
		if numeric {
			x, _ := ParseNumber(r.Rows[a][col])
			y, _ := ParseNumber(r.Rows[b][col])
			if descending {
				return x > y
			}
			return x < y
		}
		x, y := strings.ToLower(r.Rows[a][col]), strings.ToLower(r.Rows[b][col])
		if descending {
			return x > y
		}
		return x < y
	}
	sort.SliceStable(idx, func(i, j int) bool { return less(idx[i], idx[j]) })
	rows := make([][]string, len(idx))
	nulls := make([][]bool, len(idx))
	for i, k := range idx {
		rows[i], nulls[i] = r.Rows[k], r.Nulls[k]
	}
	r.Rows, r.Nulls = rows, nulls
}

// Subset gives a result with only the rows for which keep is true, in the
// same order. The rows are shared, not copied; TotalRows is the number kept.
func (r *Result) Subset(keep func(row int) bool) *Result {
	out := &Result{Columns: r.Columns, Kinds: r.Kinds, Tag: r.Tag, Duration: r.Duration}
	for i := range r.Rows {
		if keep(i) {
			out.Rows = append(out.Rows, r.Rows[i])
			out.Nulls = append(out.Nulls, r.Nulls[i])
		}
	}
	out.TotalRows = len(out.Rows)
	return out
}

// Head gives the first n rows (shared, not copied); TotalRows stays, so the
// result knows it shows only part of the rows.
func (r *Result) Head(n int) *Result {
	if n < 0 || n >= len(r.Rows) {
		return r
	}
	out := *r
	out.Rows = r.Rows[:n]
	if len(r.Nulls) > n {
		out.Nulls = r.Nulls[:n]
	}
	if out.TotalRows < len(r.Rows) {
		out.TotalRows = len(r.Rows)
	}
	return &out
}

// RowCSV writes one row as a CSV line, without a header (NULL as an empty field).
func (r *Result) RowCSV(w io.Writer, row int) error {
	if row < 0 || row >= len(r.Rows) {
		return nil
	}
	out := make([]string, len(r.Rows[row]))
	for j, v := range r.Rows[row] {
		if !r.IsNull(row, j) {
			out[j] = v
		}
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(out); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}
