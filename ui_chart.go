package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/chart"
	"QNibbler/internal/querylib"
)

// --- chart controls (Chart tab)

// updateChartControls fills the column choices for a new result. The chart
// type comes from the query in the tree (its graph, labelcol and valcol);
// for ad-hoc SQL the type chosen before is kept. It reports whether a chart
// was drawn from the query's own settings.
func (u *appUI) updateChartControls(node *querylib.Node) bool {
	res := u.master.res
	u.suppress = true
	defer func() { u.suppress = false }()
	var opts []string
	if res.HasColumns() {
		for i, c := range res.Columns {
			opts = append(opts, fmt.Sprintf("%d · %s", i, c))
		}
	}
	u.chartLabel.Options = opts
	u.chartValue.Options = opts
	u.chartLabel.ClearSelected()
	u.chartValue.ClearSelected()
	fromQuery := false
	if len(opts) > 0 {
		label, value := 0, u.firstNumericColumn(0)
		if node != nil && node.Graph() != "" {
			u.chartType.SetSelected(strings.ToUpper(node.Graph()[:1]) + node.Graph()[1:])
			fromQuery = true
			if node.LabCol < len(opts) {
				label = node.LabCol
			}
			if node.ValCol < len(opts) {
				value = node.ValCol
			}
		} else if node != nil {
			u.chartType.SetSelected("None")
		}
		u.chartLabel.SetSelectedIndex(label)
		if value >= 0 {
			u.chartValue.SetSelectedIndex(value)
		}
	}
	u.chartLabel.Refresh()
	u.chartValue.Refresh()
	u.suppress = false
	u.drawChart()
	return fromQuery && u.chart.kind != ""
}

// firstNumericColumn gives the first numeric column other than skip (-1 if none).
func (u *appUI) firstNumericColumn(skip int) int {
	for j, num := range u.master.numCols {
		if num && j != skip {
			return j
		}
	}
	return -1
}

func (u *appUI) onChartControls() {
	if u.suppress {
		return
	}
	u.drawChart()
}

// drawChart draws the chart from the current result and the controls.
func (u *appUI) drawChart() {
	kind := strings.ToLower(u.chartType.Selected)
	res := u.master.res
	switch {
	case kind == "" || kind == "none":
		u.chart.Clear()
		u.chartMsg.SetText("Pick a chart type and the columns for labels and values.")
		return
	case !res.HasColumns():
		u.chart.Clear()
		u.chartMsg.SetText("Run a query first.")
		return
	}
	li, vi := u.chartLabel.SelectedIndex(), u.chartValue.SelectedIndex()
	if li < 0 || vi < 0 {
		u.chart.Clear()
		u.chartMsg.SetText("Pick the columns for labels and values.")
		return
	}
	labels, values, err := res.Series(li, vi)
	if err != nil {
		u.chart.Clear()
		u.chartMsg.SetText(err.Error())
		return
	}
	title := "Result"
	if u.current != nil && strings.TrimSpace(u.master.sql) == strings.TrimSpace(u.current.SQL) {
		title = u.current.Name
	}
	msg := fmt.Sprintf("%d values of %s by %s.", len(values), res.Columns[vi], res.Columns[li])
	if kind == "bar" && len(values) > maxBars {
		msg += fmt.Sprintf(" The first %d are shown (sort the grid to choose which).", maxBars)
	}
	if kind == "pie" && len(values) > maxSlices {
		msg += fmt.Sprintf(" The smallest are combined into \"Other\" (%d slices at most).", maxSlices)
	}
	u.chartMsg.SetText(msg)
	u.chart.Set(kind, title, res.Columns[vi], labels, values)
}

// --- chart widget

const (
	maxBars   = 60
	maxSlices = 10
)

// chartView draws a bar, line or donut chart with canvas objects, in the
// colours of the current (light or dark) theme.
type chartView struct {
	widget.BaseWidget
	kind, title, valueName string
	labels                 []string
	values                 []float64

	donut     image.Image // cached raster of the pie
	donutSize int
	donutData string
}

func newChartView() *chartView {
	c := &chartView{}
	c.ExtendBaseWidget(c)
	return c
}

// Set shows new data.
func (c *chartView) Set(kind, title, valueName string, labels []string, values []float64) {
	c.kind, c.title, c.valueName = kind, title, valueName
	c.labels, c.values = labels, values
	c.donut = nil
	c.Refresh()
}

// Clear removes the chart.
func (c *chartView) Clear() { c.Set("", "", "", nil, nil) }

func (c *chartView) CreateRenderer() fyne.WidgetRenderer { return &chartRenderer{c: c} }

type chartRenderer struct {
	c       *chartView
	size    fyne.Size
	objects []fyne.CanvasObject
}

func (r *chartRenderer) Layout(s fyne.Size) {
	r.size = s
	r.objects = r.c.draw(s)
}

func (r *chartRenderer) MinSize() fyne.Size {
	switch r.c.kind {
	case "bar":
		n := len(r.c.values)
		if n > maxBars {
			n = maxBars
		}
		return fyne.NewSize(420, float32(60+n*barRow))
	case "line", "pie":
		return fyne.NewSize(420, 320)
	}
	return fyne.NewSize(100, 100)
}

func (r *chartRenderer) Refresh() {
	r.objects = r.c.draw(r.size)
	canvas.Refresh(r.c)
}

func (r *chartRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *chartRenderer) Destroy()                     {}

const (
	barRow   = 24
	fontSize = 12
)

func (c *chartView) draw(s fyne.Size) []fyne.CanvasObject {
	if c.kind == "" || len(c.values) == 0 || s.Width < 50 || s.Height < 50 {
		return nil
	}
	fg := themeColor(theme.ColorNameForeground)
	muted := themeColor(theme.ColorNamePlaceHolder)
	grid := withAlpha(themeColor(theme.ColorNameForeground), 40)
	d := &drawing{fg: fg, muted: muted, grid: grid}
	d.text(c.title, 0, 0, fg, 15, true, false)
	switch c.kind {
	case "bar":
		c.drawBars(d, s)
	case "line":
		c.drawLine(d, s)
	case "pie":
		c.drawPie(d, s)
	}
	return d.objs
}

// drawing collects canvas objects.
type drawing struct {
	objs            []fyne.CanvasObject
	fg, muted, grid color.Color
}

// text places a label; right aligns its end at x.
func (d *drawing) text(s string, x, y float32, col color.Color, size float32, bold, right bool) float32 {
	t := canvas.NewText(s, col)
	t.TextSize = size
	t.TextStyle = fyne.TextStyle{Bold: bold}
	ms := t.MinSize()
	if right {
		x -= ms.Width
	}
	t.Move(fyne.NewPos(x, y))
	t.Resize(ms)
	d.objs = append(d.objs, t)
	return ms.Width
}

func (d *drawing) rect(x, y, w, h float32, col color.Color, radius float32) {
	r := canvas.NewRectangle(col)
	r.CornerRadius = radius
	r.Move(fyne.NewPos(x, y))
	r.Resize(fyne.NewSize(w, h))
	d.objs = append(d.objs, r)
}

func (d *drawing) line(x1, y1, x2, y2 float32, col color.Color, width float32) {
	l := canvas.NewLine(col)
	l.StrokeWidth = width
	l.Position1 = fyne.NewPos(x1, y1)
	l.Position2 = fyne.NewPos(x2, y2)
	d.objs = append(d.objs, l)
}

func textWidth(s string, size float32) float32 {
	return fyne.MeasureText(s, size, fyne.TextStyle{}).Width
}

// fit shortens s with "…" until it is at most w wide.
func fit(s string, w, size float32) string {
	if textWidth(s, size) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if textWidth(string(r)+"…", size) <= w {
			return string(r) + "…"
		}
	}
	return "…"
}

func (c *chartView) drawBars(d *drawing, s fyne.Size) {
	labels, values := c.labels, c.values
	if len(values) > maxBars {
		labels, values = labels[:maxBars], values[:maxBars]
	}
	var longest float32
	for _, l := range labels {
		longest = float32(math.Max(float64(longest), float64(textWidth(l, fontSize))))
	}
	labelW := float32(math.Min(float64(longest+12), float64(s.Width*0.35)))
	valueW := float32(64)
	plotX := labelW + 8
	plotW := s.Width - plotX - valueW
	if plotW < 40 {
		return
	}
	top := float32(30)
	sc := chart.NiceScale(values, 5)
	bottom := top + float32(len(values)*barRow)
	for _, t := range sc.Ticks() {
		x := plotX + float32(sc.Pos(t))*plotW
		d.line(x, top-2, x, bottom, d.grid, 1)
		lbl := chart.FormatValue(t)
		d.text(lbl, x-textWidth(lbl, 11)/2, bottom+4, d.muted, 11, false, false)
	}
	x0 := plotX + float32(sc.Pos(0))*plotW
	bar := chart.Color(0)
	for i, v := range values {
		y := top + float32(i*barRow)
		d.text(fit(labels[i], labelW-4, fontSize), labelW, y+4, d.fg, fontSize, false, true)
		xa, xb := x0, plotX+float32(sc.Pos(v))*plotW
		if xb < xa {
			xa, xb = xb, xa
		}
		d.rect(xa, y+4, float32(math.Max(float64(xb-xa), 1)), barRow-8, bar, 3)
		end := plotX + float32(sc.Pos(v))*plotW
		if v >= 0 {
			d.text(chart.FormatValue(v), end+6, y+5, d.muted, 11, false, false)
		} else {
			d.text(chart.FormatValue(v), end-6, y+5, d.muted, 11, false, true)
		}
	}
}

func (c *chartView) drawLine(d *drawing, s fyne.Size) {
	values := c.values
	n := len(values)
	sc := chart.NiceScale(values, 6)
	var tickW float32
	for _, t := range sc.Ticks() {
		tickW = float32(math.Max(float64(tickW), float64(textWidth(chart.FormatValue(t), 11))))
	}
	left, top, right, bottom := tickW+14, float32(34), float32(20), float32(46)
	plotW, plotH := s.Width-left-right, s.Height-top-bottom
	if plotW < 60 || plotH < 60 {
		return
	}
	for _, t := range sc.Ticks() {
		y := top + plotH - float32(sc.Pos(t))*plotH
		d.line(left, y, left+plotW, y, d.grid, 1)
		d.text(chart.FormatValue(t), left-6, y-8, d.muted, 11, false, true)
	}
	d.text(c.valueName, left, top-18, d.muted, 11, false, false)
	xAt := func(i int) float32 {
		if n == 1 {
			return left + plotW/2
		}
		return left + plotW*float32(i)/float32(n-1)
	}
	yAt := func(v float64) float32 { return top + plotH - float32(sc.Pos(v))*plotH }
	col := chart.Color(0)
	for i := 1; i < n; i++ {
		d.line(xAt(i-1), yAt(values[i-1]), xAt(i), yAt(values[i]), col, 2.5)
	}
	if n <= 60 {
		for i, v := range values {
			dot := canvas.NewCircle(col)
			dot.Move(fyne.NewPos(xAt(i)-3.5, yAt(v)-3.5))
			dot.Resize(fyne.NewSize(7, 7))
			d.objs = append(d.objs, dot)
		}
	}
	// x labels: as many as fit
	var maxLabel float32
	for _, l := range c.labels {
		maxLabel = float32(math.Max(float64(maxLabel), float64(textWidth(l, 11))))
	}
	step := 1
	if per := plotW / float32(n); per < maxLabel+10 {
		step = int(math.Ceil(float64((maxLabel + 10) / per)))
	}
	for i := 0; i < n; i += step {
		l := fit(c.labels[i], float32(step)*plotW/float32(n)+20, 11)
		d.text(l, xAt(i)-textWidth(l, 11)/2, top+plotH+6, d.muted, 11, false, false)
	}
}

func (c *chartView) drawPie(d *drawing, s fyne.Size) {
	slices := chart.Slices(c.labels, c.values, maxSlices)
	if len(slices) == 0 {
		d.text("No positive values to show in a pie chart.", 0, 30, d.muted, fontSize, false, false)
		return
	}
	top := float32(34)
	size := float32(math.Min(float64(s.Height-top-10), float64(s.Width*0.45)))
	if size < 80 {
		return
	}
	// the raster is drawn at twice the size for sharp edges on HiDPI screens
	px := int(size*2/16) * 16
	key := fmt.Sprint(c.labels, c.values)
	if c.donut == nil || c.donutSize != px || c.donutData != key {
		c.donut, c.donutSize, c.donutData = chart.Donut(slices, px, 0.55), px, key
	}
	img := canvas.NewImageFromImage(c.donut)
	img.FillMode = canvas.ImageFillContain
	img.Move(fyne.NewPos(10, top))
	img.Resize(fyne.NewSize(size, size))
	d.objs = append(d.objs, img)

	total := 0.0
	for _, sl := range slices {
		total += sl.Value
	}
	tw := textWidth(chart.FormatValue(total), 18)
	d.text(chart.FormatValue(total), 10+size/2-tw/2, top+size/2-16, d.fg, 18, true, false)
	d.text("total", 10+size/2-textWidth("total", 11)/2, top+size/2+6, d.muted, 11, false, false)

	lx := 10 + size + 28
	lw := s.Width - lx - 10
	for i, sl := range slices {
		y := top + 8 + float32(i)*26
		d.rect(lx, y+2, 14, 14, sl.Color, 3)
		val := fmt.Sprintf("%s · %.1f%%", chart.FormatValue(sl.Value), 100*sl.Share)
		vw := textWidth(val, fontSize)
		d.text(fit(sl.Label, lw-vw-34, fontSize), lx+22, y, d.fg, fontSize, false, false)
		d.text(val, lx+lw, y, d.muted, fontSize, false, true)
	}
}

func withAlpha(c color.Color, a uint8) color.Color {
	r, g, b, _ := c.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: a}
}
