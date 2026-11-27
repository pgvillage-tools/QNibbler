package report

import (
	"fmt"
	"html"
	"html/template"
	"math"
	"strings"
	"unicode/utf8"

	"QNibbler/internal/chart"
	"QNibbler/internal/resultset"
)

// chartHTML draws the chart of a check as inline SVG ("" when there is none).
func chartHTML(cr CheckResult) template.HTML {
	if cr.Check.Chart == nil || cr.Result == nil {
		return ""
	}
	labels, values, err := cr.Result.Series(cr.Check.Chart.Label, cr.Check.Chart.Value)
	if err != nil {
		return ""
	}
	if cr.Check.Chart.Type == "pie" {
		return template.HTML(PieSVG(labels, values))
	}
	var max float64
	if cr.Check.Chart.Max != nil {
		max = *cr.Check.Chart.Max
	}
	return template.HTML(BarSVG(labels, values, cr.Result.Columns[cr.Check.Chart.Value], max))
}

func shorten(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// BarSVG draws horizontal bars (readable with long labels), at most 25. A
// max above 0 fixes the end of the axis (100 for percentages), so small
// values look small.
func BarSVG(labels []string, values []float64, valueName string, max float64) string {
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
	scaleValues := values
	if max > 0 {
		scaleValues = append(append([]float64(nil), values...), max)
	}
	sc := chart.NiceScale(scaleValues, 5)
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
			xa, y+4, w, rowH-8, chart.Hex(chart.Color(0)), html.EscapeString(labels[i]), html.EscapeString(num(v)))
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
