package report

import (
	"fmt"
	"html"
	"html/template"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"QNibbler/internal/chart"
	"QNibbler/internal/resultset"
)

// chartHTML draws the chart of a check as inline SVG ("" when there is none,
// or when the report entry shows only the table).
func chartHTML(cr CheckResult) template.HTML {
	c := cr.Check.Chart
	if c == nil || cr.Result == nil || !cr.Check.ShowsChart() {
		return ""
	}
	res := cr.Shown
	if res == nil {
		res = cr.Result
	}
	if c.Type == "heatmap" && c.Wide {
		if c.Label < 0 || c.Label >= len(res.Columns) {
			return ""
		}
		rows, cols, vals := res.WideHeat(c.Label)
		h, err := chart.BuildHeatWide(rows, cols, vals)
		if err != nil {
			return ""
		}
		return template.HTML(HeatSVG(h, "values", res.Columns[c.Label], "", c.Color))
	}
	if c.Value < 0 || c.Value >= len(res.Columns) || c.Label < 0 || c.Label >= len(res.Columns) {
		return ""
	}
	if c.Type == "heatmap" {
		if c.Col < 0 || c.Col >= len(res.Columns) || c.Col == c.Label {
			return ""
		}
		var rows, cols []string
		var vals []float64
		for r := range res.Rows {
			v, ok := resultset.ParseNumber(res.Cell(r, c.Value))
			if res.IsNull(r, c.Value) || !ok {
				continue
			}
			rows = append(rows, heatLabel(res, r, c.Label))
			cols = append(cols, heatLabel(res, r, c.Col))
			vals = append(vals, v)
		}
		h, err := chart.BuildHeat(rows, cols, vals)
		if err != nil {
			return ""
		}
		return template.HTML(HeatSVG(h, res.Columns[c.Value], res.Columns[c.Label], res.Columns[c.Col], c.Color))
	}
	labels, values, err := res.Series(c.Label, c.Value)
	if err != nil || len(values) == 0 {
		return ""
	}
	switch c.Type {
	case "pie":
		return template.HTML(PieSVG(labels, values))
	case "line":
		return template.HTML(LineSVG(labels, values, res.Columns[c.Value], c.Color))
	}
	return template.HTML(BarSVG(labels, values, res.Columns[c.Value], c.Color))
}

func heatLabel(res *resultset.Result, r, c int) string {
	if res.IsNull(r, c) {
		return "(null)"
	}
	return res.Cell(r, c)
}

func shorten(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// BarSVG draws horizontal bars (readable with long labels), at most 25, in
// the palette colour colour ("" is blue).
func BarSVG(labels []string, values []float64, valueName, colour string) string {
	const maxBars = 25
	if len(values) > maxBars {
		labels, values = labels[:maxBars], values[:maxBars]
	}
	const (
		width   = 720
		labelW  = 220
		rowH    = 24
		top     = 28
		right   = 70
		bottomH = 24
	)
	plotW := float64(width - labelW - right)
	sc := chart.ValueScale(valueName, values, 5)
	height := top + rowH*len(values) + bottomH
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %d %d" width="%d" role="img" aria-label="%s" xmlns="http://www.w3.org/2000/svg">`,
		width, height, width, html.EscapeString(valueName))
	fmt.Fprintf(&b, `<text x="%d" y="16" class="axis-title">%s</text>`, labelW, html.EscapeString(valueName))
	x0 := float64(labelW) + sc.Pos(0)*plotW
	for _, t := range sc.Ticks() {
		x := float64(labelW) + sc.Pos(t)*plotW
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" class="grid"/>`, x, top-4, x, height-bottomH)
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="tick" text-anchor="middle">%s</text>`, x, height-6, chart.FormatValue(t))
	}
	for i, v := range values {
		y := top + i*rowH
		xa, xb := x0, float64(labelW)+sc.Pos(v)*plotW
		if xb < xa {
			xa, xb = xb, xa
		}
		w := math.Max(xb-xa, 1)
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="label" text-anchor="end"><title>%s</title>%s</text>`,
			labelW-8, y+rowH/2+4, html.EscapeString(labels[i]), html.EscapeString(shorten(labels[i], 32)))
		fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="%d" rx="3" fill="%s"><title>%s: %s</title></rect>`,
			xa, y+4, w, rowH-8, chart.Hex(chart.ColorByName(colour)), html.EscapeString(labels[i]), html.EscapeString(num(v)))
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="value">%s</text>`, xb+6, y+rowH/2+4, chart.FormatValue(v))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// PieSVG draws a donut with a legend; beyond 8 slices the rest is "Other".
func PieSVG(labels []string, values []float64) string {
	slices := chart.Slices(labels, values, 8)
	if len(slices) == 0 {
		return ""
	}
	const (
		size  = 220
		r     = 100.0
		hole  = 0.58
		legX  = 250
		lineH = 24
	)
	height := size
	if h := len(slices)*lineH + 16; h > height {
		height = h
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 640 %d" width="640" role="img" xmlns="http://www.w3.org/2000/svg">`, height)
	cx, cy := 110.0, float64(size)/2
	if len(slices) == 1 {
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-width="%.1f"/>`,
			cx, cy, r*(1+hole)/2, chart.Hex(slices[0].Color), r*(1-hole))
	} else {
		start := 0.0
		for _, s := range slices {
			end := start + s.Share
			b.WriteString(arcPath(cx, cy, r, r*hole, start, end, chart.Hex(s.Color),
				fmt.Sprintf("%s: %s (%.1f%%)", s.Label, num(s.Value), 100*s.Share)))
			start = end
		}
	}
	for i, s := range slices {
		y := 16 + i*lineH
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="14" height="14" rx="3" fill="%s"/>`, legX, y, chart.Hex(s.Color))
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="label">%s <tspan class="muted">%s · %.1f%%</tspan></text>`,
			legX+22, y+12, html.EscapeString(shorten(s.Label, 36)), chart.FormatValue(s.Value), 100*s.Share)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// LineSVG draws the values in the order of the result as a line with dots,
// in the palette colour colour; at most 25 labels are written under the axis.
func LineSVG(labels []string, values []float64, valueName, colour string) string {
	const (
		width  = 720
		height = 300
		left   = 70
		right  = 20
		top    = 28
		bottom = 56
	)
	n := len(values)
	if n == 0 {
		return ""
	}
	sc := chart.ValueScale(valueName, values, 5)
	plotW, plotH := float64(width-left-right), float64(height-top-bottom)
	x := func(i int) float64 {
		if n == 1 {
			return float64(left) + plotW/2
		}
		return float64(left) + plotW*float64(i)/float64(n-1)
	}
	y := func(v float64) float64 { return float64(top) + plotH*(1-sc.Pos(v)) }
	col := chart.Hex(chart.ColorByName(colour))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %d %d" width="%d" role="img" aria-label="%s" xmlns="http://www.w3.org/2000/svg">`,
		width, height, width, html.EscapeString(valueName))
	fmt.Fprintf(&b, `<text x="%d" y="16" class="axis-title">%s</text>`, left, html.EscapeString(valueName))
	for _, t := range sc.Ticks() {
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" class="grid"/>`, left, y(t), width-right, y(t))
		fmt.Fprintf(&b, `<text x="%d" y="%.1f" class="tick" text-anchor="end">%s</text>`, left-6, y(t)+4, chart.FormatValue(t))
	}
	step := 1
	if n > 25 {
		step = (n + 24) / 25
	}
	for i := 0; i < n; i += step {
		fmt.Fprintf(&b, `<text class="tick" text-anchor="end" transform="translate(%.1f %d) rotate(-35)">%s</text>`,
			x(i)+4, height-bottom+16, html.EscapeString(shorten(labels[i], 14)))
	}
	var pts strings.Builder
	for i, v := range values {
		fmt.Fprintf(&pts, "%.1f,%.1f ", x(i), y(v))
	}
	fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="2" stroke-linejoin="round"/>`, strings.TrimSpace(pts.String()), col)
	if n <= 100 {
		for i, v := range values {
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="3" fill="%s"><title>%s: %s</title></circle>`,
				x(i), y(v), col, html.EscapeString(labels[i]), html.EscapeString(num(v)))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// HeatSVG draws a heatmap grid: rows down, columns across, the colour of a
// cell from light (low) to full (high). A legend under the title says which colour
// is the lowest and which the highest value, and what an empty cell means, as in
// QNibbler's Chart tab: the values can be read without pointing, also on paper.
func HeatSVG(h *chart.Heat, valueName, rowName, colName, colour string) string {
	const (
		left = 160
		top  = 92 // under the title, the legend and the column labels
		maxW = 720
	)
	cell := 28
	if w := (maxW - left) / len(h.Cols); w < cell {
		cell = w
	}
	if cell < 10 {
		cell = 10
	}
	cellH := 22
	base := chart.ColorByName(colour)
	legend, legendW := heatLegend(h, base)
	width := left + cell*len(h.Cols) + 10
	if legendW > width {
		width = legendW
	}
	height := top + cellH*len(h.Rows) + 10
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %d %d" width="%d" role="img" aria-label="%s" xmlns="http://www.w3.org/2000/svg">`,
		width, height, width, html.EscapeString(valueName))
	if colName == "" { // the wide form: the columns are the query's number columns
		fmt.Fprintf(&b, `<text x="0" y="16" class="axis-title">%s by %s (rows) and the number columns</text>`,
			html.EscapeString(valueName), html.EscapeString(rowName))
	} else {
		fmt.Fprintf(&b, `<text x="0" y="16" class="axis-title">%s by %s (rows) and %s (columns)</text>`,
			html.EscapeString(valueName), html.EscapeString(rowName), html.EscapeString(colName))
	}
	b.WriteString(legend)
	for c, name := range h.Cols {
		fmt.Fprintf(&b, `<text class="tick" transform="translate(%d %d) rotate(-45)">%s</text>`,
			left+c*cell+cell/2, top-6, html.EscapeString(shorten(name, 10)))
	}
	for r, name := range h.Rows {
		y := top + r*cellH
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="label" text-anchor="end"><title>%s</title>%s</text>`,
			left-8, y+cellH/2+4, html.EscapeString(name), html.EscapeString(shorten(name, 22)))
		for c := range h.Cols {
			v, ok := h.Value(r, c)
			if !ok {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" class="heat-empty"/>`, left+c*cell+1, y+1, cell-2, cellH-2)
				continue
			}
			col := chart.HeatColor(base, h.Share(v))
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="2" fill="%s" fill-opacity="%.2f"><title>%s · %s: %s</title></rect>`,
				left+c*cell+1, y+1, cell-2, cellH-2, chart.Hex(col), float64(col.A)/255,
				html.EscapeString(name), html.EscapeString(h.Cols[c]), html.EscapeString(num(v)))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// heatLegend draws "low 1 ▮▮▮…▮ 7 high  □ no value" on the line under the title, and
// gives its width (text widths estimated, generously, for 11 px text).
func heatLegend(h *chart.Heat, base color.NRGBA) (string, int) {
	const (
		y     = 38 // top of the colour strip
		steps = 24
		step  = 6
	)
	textW := func(s string) int { return int(float64(len([]rune(s)))*6.6) + 2 }
	var b strings.Builder
	b.WriteString(`<g class="heat-legend">`)
	low := "low " + chart.FormatValue(h.Min)
	fmt.Fprintf(&b, `<text x="0" y="%d" class="tick">%s</text>`, y+10, html.EscapeString(low))
	x := textW(low) + 8
	for i := 0; i < steps; i++ {
		col := chart.HeatColor(base, float64(i)/(steps-1))
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="12" fill="%s" fill-opacity="%.2f"/>`,
			x+i*step, y, step, chart.Hex(col), float64(col.A)/255)
	}
	x += steps*step + 8
	high := chart.FormatValue(h.Max) + " high"
	fmt.Fprintf(&b, `<text x="%d" y="%d" class="tick">%s</text>`, x, y+10, html.EscapeString(high))
	x += textW(high) + 24
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="12" height="12" class="heat-empty"/>`, x, y)
	fmt.Fprintf(&b, `<text x="%d" y="%d" class="tick">no value</text>`, x+18, y+10)
	x += 18 + textW("no value")
	b.WriteString(`</g>`)
	return b.String(), x + 4
}

// arcPath is one donut segment from fraction a to b (0 = 12 o'clock, clockwise).
func arcPath(cx, cy, rOut, rIn, a, b float64, fill, title string) string {
	pt := func(r, f float64) (float64, float64) {
		ang := 2 * math.Pi * f
		return cx + r*math.Sin(ang), cy - r*math.Cos(ang)
	}
	large := 0
	if b-a > 0.5 {
		large = 1
	}
	x1, y1 := pt(rOut, a)
	x2, y2 := pt(rOut, b)
	x3, y3 := pt(rIn, b)
	x4, y4 := pt(rIn, a)
	return fmt.Sprintf(`<path d="M%.2f %.2f A%.1f %.1f 0 %d 1 %.2f %.2f L%.2f %.2f A%.1f %.1f 0 %d 0 %.2f %.2f Z" fill="%s" stroke="var(--bg)" stroke-width="1.5"><title>%s</title></path>`,
		x1, y1, rOut, rOut, large, x2, y2, x3, y3, rIn, rIn, large, x4, y4, fill, html.EscapeString(title))
}

// numericColumns marks the columns to right-align.
func numericColumns(res *resultset.Result) []bool {
	if res == nil {
		return nil
	}
	out := make([]bool, len(res.Columns))
	for j := range res.Columns {
		out[j] = res.NumericColumn(j)
	}
	return out
}
