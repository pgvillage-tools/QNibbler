package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/chart"
	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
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
	u.chartCol.Options = opts
	u.chartLabel.ClearSelected()
	u.chartValue.ClearSelected()
	u.chartCol.ClearSelected()
	fromQuery := false
	if len(opts) > 0 {
		label, value := 0, u.firstNumericColumn(0)
		col := -1
		if node != nil && node.Graph() != "" {
			u.chartType.SetSelected(strings.ToUpper(node.Graph()[:1]) + node.Graph()[1:])
			fromQuery = true
			if node.LabCol < len(opts) {
				label = node.LabCol
			}
			if node.ValCol < len(opts) {
				value = node.ValCol
			}
			if node.Graph() == "heatmap" && node.ColCol < len(opts) {
				col = node.ColCol
			}
			if node.Graph() == "heatmap" {
				u.chartLayout.SetSelected(layoutOf(node))
			}
			u.chartColor.SetSelected(colorChoice(node.Color))
		} else if node != nil {
			u.chartType.SetSelected("None")
			u.chartColor.SetSelected(colorChoice(""))
		}
		if strings.EqualFold(u.chartType.Selected, "heatmap") && col < 0 && !u.wideHeat() {
			label, col, value = heatDefaults(u.master.numCols)
		}
		u.chartLabel.SetSelectedIndex(label)
		if value >= 0 {
			u.chartValue.SetSelectedIndex(value)
		}
		if col >= 0 {
			u.chartCol.SetSelectedIndex(col)
		}
	}
	u.chartLabel.Refresh()
	u.chartValue.Refresh()
	u.chartCol.Refresh()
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
	if strings.EqualFold(u.chartType.Selected, "heatmap") && !u.wideHeat() && u.chartCol.SelectedIndex() < 0 && len(u.chartCol.Options) > 0 {
		// just switched to a heatmap: rows, columns and value from the result
		l, c, v := heatDefaults(u.master.numCols)
		u.suppress = true
		u.chartLabel.SetSelectedIndex(l)
		u.chartCol.SetSelectedIndex(c)
		if v >= 0 {
			u.chartValue.SetSelectedIndex(v)
		}
		u.suppress = false
	}
	u.drawChart()
}

// heatDefaults: rows from the first column, columns from the second, values
// from the first numeric column after those two (the last column if none).
func heatDefaults(numCols []bool) (rows, cols, value int) {
	n := len(numCols)
	if n < 2 {
		return 0, 0, n - 1
	}
	for j := 2; j < n; j++ {
		if numCols[j] {
			return 0, 1, j
		}
	}
	return 0, 1, n - 1
}

// showChartCols shows the Columns choice for a heatmap only, and calls the
// first choice Rows there.
func (u *appUI) showChartCols(kind string) {
	if kind == "bar" || kind == "line" || kind == "heatmap" {
		u.chartColorTxt.Show()
		u.chartColor.Show()
		u.chartSwatch.FillColor = chart.ColorByName(u.chartColor.Selected)
		u.chartSwatch.Show()
		u.chartSwatch.Refresh()
	} else {
		u.chartColorTxt.Hide()
		u.chartColor.Hide()
		u.chartSwatch.Hide()
	}
	switch {
	case kind == "heatmap" && u.wideHeat():
		// wide: the rows from one column, every number column is a column
		u.chartLayout.Show()
		u.chartLabelTxt.SetText("Rows")
		u.chartColTxt.Hide()
		u.chartCol.Hide()
		u.chartValueTxt.Hide()
		u.chartValue.Hide()
	case kind == "heatmap":
		u.chartLayout.Show()
		u.chartLabelTxt.SetText("Rows")
		u.chartColTxt.Show()
		u.chartCol.Show()
		u.chartValueTxt.Show()
		u.chartValue.Show()
	default:
		u.chartLayout.Hide()
		u.chartLabelTxt.SetText("Labels")
		u.chartColTxt.Hide()
		u.chartCol.Hide()
		u.chartValueTxt.Show()
		u.chartValue.Show()
	}
}

// The layouts of a heatmap, as the Chart tab and the edit dialog show them.
const (
	layoutLong = "Long"
	layoutWide = "Wide"
)

// wideHeat: the Chart tab is set to a heatmap in the wide form.
func (u *appUI) wideHeat() bool { return u.chartLayout != nil && u.chartLayout.Selected == layoutWide }

// layoutOf is the layout choice for a query's heatmap.
func layoutOf(n *querylib.Node) string {
	if n != nil && n.WideHeat() {
		return layoutWide
	}
	return layoutLong
}

// heatLayoutToStore is the heat_layout to store for a layout choice.
func heatLayoutToStore(graph, layout string) string {
	if strings.EqualFold(graph, "heatmap") && layout == layoutWide {
		return querylib.HeatWide
	}
	return ""
}

// setChartMsg sets the line above the chart (and what returns after hovering).
func (u *appUI) setChartMsg(text string) {
	u.chartBase = text
	u.chartMsg.SetText(text)
}

// drawChart draws the chart from the current result and the controls.
func (u *appUI) drawChart() {
	kind := strings.ToLower(u.chartType.Selected)
	res := u.master.res
	u.showChartCols(kind)
	u.chart.color = chart.ColorByName(u.chartColor.Selected)
	switch {
	case kind == "" || kind == "none":
		u.chart.Clear()
		u.setChartMsg("Pick a chart type and the columns for labels and values.")
		return
	case !res.HasColumns():
		u.chart.Clear()
		u.setChartMsg("Run a query first.")
		return
	}
	if kind == "heatmap" {
		u.drawHeat()
		return
	}
	li, vi := u.chartLabel.SelectedIndex(), u.chartValue.SelectedIndex()
	if li < 0 || vi < 0 {
		u.chart.Clear()
		u.setChartMsg("Pick the columns for labels and values.")
		return
	}
	labels, values, err := res.Series(li, vi)
	if err != nil {
		u.chart.Clear()
		u.setChartMsg(err.Error())
		return
	}
	title := "Result"
	if u.current != nil && strings.TrimSpace(u.master.sql) == strings.TrimSpace(u.current.SQL) {
		title = u.current.Name
	}
	msg := fmt.Sprintf("%s of %s by %s.", countWord(len(values), "value", "values"), res.Columns[vi], res.Columns[li])
	if kind == "bar" && len(values) > maxBars {
		msg += fmt.Sprintf(" The first %d are shown (sort the grid to choose which).", maxBars)
	}
	if kind == "pie" && len(values) > maxSlices {
		msg += fmt.Sprintf(" The smallest are combined into \"Other\" (%d slices at most).", maxSlices)
	}
	u.setChartMsg(msg)
	u.chart.Set(kind, title, res.Columns[vi], labels, values)
}

// drawHeatWide draws a heatmap of a result in the wide form: the rows from the
// chosen column, every number column a heatmap column in the order of the SQL.
func (u *appUI) drawHeatWide() {
	res := u.master.res
	li := u.chartLabel.SelectedIndex()
	if li < 0 {
		u.chart.Clear()
		u.setChartMsg("Pick the column for the rows; every number column becomes a column of the heatmap.")
		return
	}
	rows, cols, vals := res.WideHeat(li)
	h, err := chart.BuildHeatWide(rows, cols, vals)
	if err != nil {
		u.chart.Clear()
		u.setChartMsg(err.Error())
		return
	}
	title := "Result"
	if u.current != nil && strings.TrimSpace(u.master.sql) == strings.TrimSpace(u.current.SQL) {
		title = u.current.Name
	}
	msg := fmt.Sprintf("%s (rows) by the number columns %s: %d × %d, %d with a value. Point at a cell for its value.",
		res.Columns[li], strings.Join(cols, ", "), len(h.Rows), len(h.Cols), h.Filled)
	if h.Summed {
		msg += " Rows with the same " + res.Columns[li] + " are added up."
	}
	u.setChartMsg(msg)
	u.chart.SetHeat(title, "value", res.Columns[li], "column", h)
}

// drawHeat draws the heatmap: rows, columns and value from three columns.
func (u *appUI) drawHeat() {
	if u.wideHeat() {
		u.drawHeatWide()
		return
	}
	res := u.master.res
	li, ci, vi := u.chartLabel.SelectedIndex(), u.chartCol.SelectedIndex(), u.chartValue.SelectedIndex()
	if li < 0 || ci < 0 || vi < 0 {
		u.chart.Clear()
		u.setChartMsg("Pick the columns for the rows, the columns and the values.")
		return
	}
	if li == ci {
		u.chart.Clear()
		u.setChartMsg("Rows and columns need two different columns of the result.")
		return
	}
	var rows, cols []string
	var vals []float64
	skipped := 0
	label := func(r, c int) string {
		if res.IsNull(r, c) {
			return "(null)"
		}
		return res.Cell(r, c)
	}
	for r := range res.Rows {
		v, ok := resultset.ParseNumber(res.Cell(r, vi))
		if res.IsNull(r, vi) || !ok {
			skipped++
			continue
		}
		rows = append(rows, label(r, li))
		cols = append(cols, label(r, ci))
		vals = append(vals, v)
	}
	h, err := chart.BuildHeat(rows, cols, vals)
	if err != nil {
		u.chart.Clear()
		if len(vals) == 0 && skipped > 0 {
			err = fmt.Errorf("Column %s has no numbers to show.", res.Columns[vi])
		}
		u.setChartMsg(err.Error())
		return
	}
	title := "Result"
	if u.current != nil && strings.TrimSpace(u.master.sql) == strings.TrimSpace(u.current.SQL) {
		title = u.current.Name
	}
	msg := fmt.Sprintf("%s by %s (rows) and %s (columns): %d × %d, %d with a value. Point at a cell for its value.",
		res.Columns[vi], res.Columns[li], res.Columns[ci], len(h.Rows), len(h.Cols), h.Filled)
	if h.Summed {
		msg += " Pairs that came more than once are added up."
	}
	if skipped > 0 {
		msg += " " + countWord(skipped, "row without a number is", "rows without a number are") + " left out."
	}
	u.setChartMsg(msg)
	u.chart.SetHeat(title, res.Columns[vi], res.Columns[li], res.Columns[ci], h)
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

	color            color.NRGBA // bar, line and heatmap colour
	heat             *chart.Heat
	rowName, colName string
	onHover          func(info string) // a heatmap cell under the mouse ("" when it leaves)
	hx, hy, hw, hh   float32           // the heatmap grid: left, top, cell width, row height
	hoverCell        [2]int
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
	c.heat = nil
	c.Refresh()
}

// SetHeat shows a heatmap.
func (c *chartView) SetHeat(title, valueName, rowName, colName string, h *chart.Heat) {
	c.kind, c.title, c.valueName = "heatmap", title, valueName
	c.rowName, c.colName = rowName, colName
	c.labels, c.values = nil, nil
	c.heat = h
	c.hoverCell = [2]int{-1, -1}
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
	case "heatmap":
		if h := r.c.heat; h != nil {
			return fyne.NewSize(420, heatTop+float32(len(h.Rows))*heatRow+12)
		}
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
	if c.kind == "" || (len(c.values) == 0 && c.heat == nil) || s.Width < 50 || s.Height < 50 {
		return nil
	}
	fg := themeColor(theme.ColorNameForeground)
	muted := themeColor(theme.ColorNamePlaceHolder)
	grid := withAlpha(themeColor(theme.ColorNameForeground), 40)
	d := &drawing{fg: fg, muted: muted, grid: grid}
	d.text(c.title, theme.InnerPadding(), 0, fg, 15, true, false) // the same indent as the text above the chart
	switch c.kind {
	case "bar":
		c.drawBars(d, s)
	case "line":
		c.drawLine(d, s)
	case "pie":
		c.drawPie(d, s)
	case "heatmap":
		c.drawHeat(d, s)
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
	sc := chart.ValueScale(c.valueName, values, 5)
	bottom := top + float32(len(values)*barRow)
	for _, t := range sc.Ticks() {
		x := plotX + float32(sc.Pos(t))*plotW
		d.line(x, top-2, x, bottom, d.grid, 1)
		lbl := chart.FormatValue(t)
		d.text(lbl, x-textWidth(lbl, 11)/2, bottom+4, d.muted, 11, false, false)
	}
	x0 := plotX + float32(sc.Pos(0))*plotW
	bar := c.base()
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
	sc := chart.ValueScale(c.valueName, values, 6)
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
	col := c.base()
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

// --- heatmap

const (
	heatTop = 88 // the grid starts under the title, the legend and the column labels
	heatRow = 26
)

func (c *chartView) drawHeat(d *drawing, s fyne.Size) {
	h := c.heat
	if h == nil {
		return
	}
	// legend: low → high in the one colour, and what an empty cell means
	ly := float32(32)
	x := d.text("low "+chart.FormatValue(h.Min), 0, ly, d.muted, 11, false, false) + 8
	const steps = 24
	for i := 0; i < steps; i++ {
		d.rect(x+float32(i)*6, ly+2, 6, 12, chart.HeatColor(c.base(), float64(i)/(steps-1)), 0)
	}
	x += steps*6 + 8
	x += d.text(chart.FormatValue(h.Max)+" high", x, ly, d.muted, 11, false, false) + 24
	d.rect(x, ly+2, 12, 12, heatEmpty, 2)
	d.text("no value", x+18, ly, d.muted, 11, false, false)

	// row labels on the left
	var longest float32
	for _, r := range h.Rows {
		longest = float32(math.Max(float64(longest), float64(textWidth(r, fontSize))))
	}
	// the left side holds the row labels and the rows' name
	longest = float32(math.Max(float64(longest), float64(fyne.MeasureText(c.rowName, 11, fyne.TextStyle{Bold: true}).Width)))
	left := float32(math.Min(float64(longest+14), float64(s.Width*0.3)))
	gridW := s.Width - left - 4
	if gridW < 60 {
		return
	}
	cw := gridW / float32(len(h.Cols))
	c.hx, c.hy, c.hw, c.hh = left, heatTop, cw, heatRow

	// column labels: as many as fit
	var maxLabel float32
	for _, l := range h.Cols {
		maxLabel = float32(math.Max(float64(maxLabel), float64(textWidth(l, 11))))
	}
	step := 1
	if cw < maxLabel+6 {
		step = int(math.Ceil(float64((maxLabel + 6) / cw)))
	}
	// the columns' name above the column labels, from where the grid starts
	d.text(fit(c.colName+" →", gridW, 11), left+2, heatTop-38, d.muted, 11, true, false)
	for j := 0; j < len(h.Cols); j += step {
		l := fit(h.Cols[j], float32(step)*cw-2, 11)
		d.text(l, left+float32(j)*cw+cw/2-textWidth(l, 11)/2, heatTop-20, d.muted, 11, false, false)
	}
	d.text(fit(c.rowName, left-8, 11), left-8, heatTop-20, d.muted, 11, true, true)

	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for i, rl := range h.Rows {
		y := heatTop + float32(i)*heatRow
		d.text(fit(rl, left-10, fontSize), left-8, y+5, d.fg, fontSize, false, true)
		for j := range h.Cols {
			cx := left + float32(j)*cw
			v, ok := h.Value(i, j)
			if !ok {
				d.rect(cx+1, y+1, cw-2, heatRow-2, heatEmpty, 2)
				continue
			}
			t := h.Share(v)
			d.rect(cx+1, y+1, cw-2, heatRow-2, chart.HeatColor(c.base(), t), 2)
			txt := chart.FormatValue(v)
			if tw := textWidth(txt, 11); tw <= cw-6 {
				col := d.fg
				if chart.HeatDark(t) {
					col = white
				}
				d.text(txt, cx+cw/2-tw/2, y+6, col, 11, false, false)
			}
		}
	}
}

// base is the chart's colour (blue when none was set).
func (c *chartView) base() color.NRGBA {
	if c.color.A == 0 {
		return chart.Color(0)
	}
	return c.color
}

// colorChoices are the palette colours as the selectors show them: "Blue" …
func colorChoices() []string {
	out := make([]string, len(chart.ColorNames))
	for i, n := range chart.ColorNames {
		out[i] = strings.ToUpper(n[:1]) + n[1:]
	}
	return out
}

// colorChoice gives the selector text of a stored colour name ("" is Blue).
func colorChoice(name string) string { return colorChoices()[chart.ColorIndex(name)] }

// colorToStore gives the name to store for a selector text: "" for blue, the
// default, so queries without a colour stay as they were.
func colorToStore(choice string) string {
	if i := chart.ColorIndex(choice); i > 0 {
		return chart.ColorNames[i]
	}
	return ""
}

// newSwatch is the small square showing the chosen colour.
func newSwatch() *canvas.Rectangle {
	r := canvas.NewRectangle(chart.Color(0))
	r.CornerRadius = 3
	r.SetMinSize(fyne.NewSize(16, 16))
	return r
}

// heatEmpty is the colour of a cell without a value.
var heatEmpty = color.NRGBA{R: 128, G: 128, B: 128, A: 35}

// cellAt gives the heatmap cell under a point (-1, -1 if none).
func (c *chartView) cellAt(p fyne.Position) (int, int) {
	h := c.heat
	if h == nil || c.hw <= 0 || p.X < c.hx || p.Y < c.hy {
		return -1, -1
	}
	col := int((p.X - c.hx) / c.hw)
	row := int((p.Y - c.hy) / c.hh)
	if row < 0 || row >= len(h.Rows) || col < 0 || col >= len(h.Cols) {
		return -1, -1
	}
	return row, col
}

func (c *chartView) MouseIn(e *desktop.MouseEvent) { c.MouseMoved(e) }

func (c *chartView) MouseMoved(e *desktop.MouseEvent) {
	if c.heat == nil || c.onHover == nil {
		return
	}
	r, col := c.cellAt(e.Position)
	if [2]int{r, col} == c.hoverCell {
		return
	}
	c.hoverCell = [2]int{r, col}
	if r < 0 {
		c.onHover("")
		return
	}
	h := c.heat
	val := "no value"
	if v, ok := h.Value(r, col); ok {
		val = c.valueName + " " + chart.FormatValue(v)
	}
	c.onHover(fmt.Sprintf("%s %s · %s %s · %s", c.rowName, h.Rows[r], c.colName, h.Cols[col], val))
}

func (c *chartView) MouseOut() {
	if c.heat != nil && c.onHover != nil {
		c.hoverCell = [2]int{-1, -1}
		c.onHover("")
	}
}

var _ desktop.Hoverable = (*chartView)(nil)
