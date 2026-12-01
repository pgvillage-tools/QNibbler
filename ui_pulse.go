package main

import (
	"context"
	"image"
	"image/color"
	"math"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
	"QNibbler/internal/pulse"
	"QNibbler/internal/querylib"
)

// Server pulse: a separate window with nine tiles, each a vital sign of the
// server as a big number with a sparkline of the last 5, 15 or 30 minutes. It
// samples with one small query on its own read-only connection, so it keeps
// beating while the main window runs a heavy query. Nothing is stored; a click
// on a tile opens the matching query in the main window.

type pulseWindow struct {
	u        *appUI
	w        fyne.Window
	sess     *pg.Session
	hist     *pulse.History
	prev     *pulse.Sample
	tiles    [pulse.NumTiles]*pulseTile
	status   *widget.Label
	mascot   *mascot
	paused   atomic.Bool
	interval atomic.Int64 // nanoseconds
	stop     chan struct{}
	wake     chan struct{}
}

type pulseTile struct {
	big    *canvas.Text
	detail *widget.Label
	spark  *canvas.Raster
	box    fyne.CanvasObject
}

var pulseIntervals = []string{"2 s", "5 s", "10 s", "30 s"}
var pulseKeeps = []string{"5 minutes", "15 minutes", "30 minutes"}

func parseChoice(s string, unit time.Duration) time.Duration {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return time.Duration(n) * unit
}

// openPulse opens the pulse window (or brings it to the front).
func (u *appUI) openPulse() {
	if u.pulse != nil {
		u.pulse.w.RequestFocus()
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	params := u.sess.Params()
	params.ReadOnly = true
	pw := &pulseWindow{u: u, hist: &pulse.History{Keep: 5 * time.Minute},
		stop: make(chan struct{}), wake: make(chan struct{}, 1)}
	pw.interval.Store(int64(2 * time.Second))
	name := params.Label()
	if u.connProfile != nil {
		name = u.connProfile.Name
	}
	pw.w = u.a.NewWindow("Server pulse – " + name)
	pw.w.SetIcon(appIcon)
	pw.w.SetContent(pw.build())
	pw.w.Resize(fyne.NewSize(1000, 640))
	pw.w.SetOnClosed(pw.close)
	u.pulse = pw
	pw.w.Show()
	pw.setStatus("Connecting a separate read-only connection…", false)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sess, err := pg.Connect(ctx, params)
		fyne.Do(func() {
			if err != nil {
				pw.setStatus("Could not connect: "+err.Error(), true)
				return
			}
			select {
			case <-pw.stop: // closed while connecting
				go sess.Close(context.Background())
				return
			default:
			}
			pw.sess = sess
			go pw.loop()
		})
	}()
}

// closePulse closes the pulse window (disconnect, other server).
func (u *appUI) closePulse() {
	if u.pulse != nil {
		u.pulse.w.Close()
	}
}

func (pw *pulseWindow) build() fyne.CanvasObject {
	interval := widget.NewSelect(pulseIntervals, func(s string) {
		pw.interval.Store(int64(parseChoice(s, time.Second)))
		pw.poke()
	})
	interval.SetSelected("2 s")
	keep := widget.NewSelect(pulseKeeps, func(s string) {
		pw.hist.Keep = parseChoice(s, time.Minute)
		pw.hist.Trim()
		pw.redraw()
	})
	keep.SetSelected("5 minutes")
	var pause *widget.Button
	pause = widget.NewButtonWithIcon("Pause", theme.MediaPauseIcon(), func() {
		if pw.paused.Load() {
			pw.paused.Store(false)
			pause.SetText("Pause")
			pause.SetIcon(theme.MediaPauseIcon())
			pw.poke()
		} else {
			pw.paused.Store(true)
			pause.SetText("Resume")
			pause.SetIcon(theme.MediaPlayIcon())
			pw.setStatus("Paused: the picture stays as it is", false)
		}
	})
	top := container.NewHBox(widget.NewLabel("Every"), interval, widget.NewLabel("History"), keep,
		layout.NewSpacer(), pause)

	grid := container.NewGridWithColumns(3)
	for i := 0; i < pulse.NumTiles; i++ {
		t := pw.newTile(i)
		pw.tiles[i] = t
		grid.Add(t.box)
	}
	pw.status = widget.NewLabel("")
	pw.status.Truncation = fyne.TextTruncateEllipsis
	pw.mascot = newMascot()
	bottom := container.NewBorder(nil, nil, container.NewCenter(pw.mascot.img), nil, pw.status)
	return container.NewBorder(top, bottom, nil, nil, container.NewPadded(grid))
}

func (pw *pulseWindow) newTile(i int) *pulseTile {
	t := &pulseTile{}
	title := widget.NewLabelWithStyle(pulse.Tiles[i].Title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	t.big = canvas.NewText("…", themeColor(theme.ColorNameForeground))
	t.big.TextSize = 26
	t.big.TextStyle = fyne.TextStyle{Bold: true}
	t.detail = widget.NewLabel("")
	t.detail.Truncation = fyne.TextTruncateEllipsis
	t.detail.Importance = widget.LowImportance
	tile := i
	t.spark = canvas.NewRaster(func(w, h int) image.Image { return pw.drawSpark(tile, w, h) })
	t.spark.SetMinSize(fyne.NewSize(200, 56))
	bg := canvas.NewRectangle(themeColor(theme.ColorNameInputBackground))
	bg.CornerRadius = 6
	body := container.NewBorder(container.NewVBox(title, container.NewPadded(t.big)), t.detail, nil, nil, t.spark)
	tap := newTapArea(func() {
		if tile == pulse.Locks {
			pw.u.openLockTree() // who blocks whom; its "As a table" opens Blocked sessions
			return
		}
		pw.u.lookAtPath(pulse.Tiles[tile].See)
	})
	t.box = container.NewStack(bg, container.NewPadded(body), tap)
	return t
}

// drawSpark draws the sparkline of a tile at its real pixel size: the main
// value as a line with a light fill, the second value (if any) as a thin line.
func (pw *pulseWindow) drawSpark(tile, w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w < 4 || h < 4 || pw.hist == nil {
		return img
	}
	main := pw.hist.Series(tile, 0)
	var second []float64
	if pulse.Tiles[tile].Second {
		second = pw.hist.Series(tile, 1)
	}
	if len(main) < 2 {
		return img
	}
	lo, hi := 0.0, 0.0
	first := true
	for _, s := range [][]float64{main, second} {
		for _, v := range s {
			if math.IsNaN(v) {
				continue
			}
			if first {
				lo, hi, first = v, v, false
			}
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	if first {
		return img
	}
	if tile != pulse.CacheHit {
		lo = math.Min(lo, 0) // counts and rates start at 0
	}
	if hi-lo < 1e-9 {
		hi = lo + 1
	}
	last, _ := pw.hist.Last()
	_, _, lvl := pulse.Show(tile, last)
	lineC := toNRGBA(themeColor(theme.ColorNamePrimary))
	switch lvl {
	case pulse.Warn:
		lineC = toNRGBA(themeColor(theme.ColorNameWarning))
	case pulse.Crit:
		lineC = toNRGBA(themeColor(theme.ColorNameError))
	}
	fill := lineC
	fill.A = 45
	n := len(main)
	px := func(i int) int { return int(math.Round(float64(i) * float64(w-1) / float64(n-1))) }
	py := func(v float64) int {
		return h - 2 - int(math.Round((v-lo)/(hi-lo)*float64(h-4)))
	}
	thick := int(math.Max(1, math.Round(float64(h)/40)))
	plot := func(s []float64, c color.NRGBA, area bool, t int) {
		for i := 1; i < len(s); i++ {
			if math.IsNaN(s[i-1]) || math.IsNaN(s[i]) {
				continue
			}
			x0, y0, x1, y1 := px(i-1), py(s[i-1]), px(i), py(s[i])
			if area {
				for x := x0; x <= x1; x++ {
					y := y0
					if x1 > x0 {
						y = y0 + (y1-y0)*(x-x0)/(x1-x0)
					}
					for yy := y; yy < h; yy++ {
						img.SetNRGBA(x, yy, fill)
					}
				}
			}
			line(img, x0, y0, x1, y1, c, t)
		}
	}
	plot(main, lineC, true, thick+1)
	if second != nil {
		plot(second, toNRGBA(themeColor(theme.ColorNameWarning)), false, thick)
	}
	return img
}

// line draws a straight line of thickness t (Bresenham).
func line(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA, t int) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		for ox := 0; ox < t; ox++ {
			for oy := 0; oy < t; oy++ {
				if image.Pt(x0+ox, y0-oy).In(img.Rect) {
					img.SetNRGBA(x0+ox, y0-oy, c)
				}
			}
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * err; e2 >= dy {
			err += dy
			x0 += sx
		} else {
			err += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func toNRGBA(c color.Color) color.NRGBA {
	r, g, b, a := c.RGBA()
	if a == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{uint8(r * 0xffff / a >> 8), uint8(g * 0xffff / a >> 8), uint8(b * 0xffff / a >> 8), uint8(a >> 8)}
}

// poke wakes the sampling loop (after a new interval or Resume).
func (pw *pulseWindow) poke() {
	select {
	case pw.wake <- struct{}{}:
	default:
	}
}

// loop samples the server until the window closes.
func (pw *pulseWindow) loop() {
	for {
		if !pw.paused.Load() {
			pw.sample()
		}
		select {
		case <-pw.stop:
			return
		case <-pw.wake:
		case <-time.After(time.Duration(pw.interval.Load())):
		}
	}
}

func (pw *pulseWindow) sample() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := pw.sess.Run(ctx, pulse.SQL, 1)
	at := time.Now()
	fyne.Do(func() {
		select {
		case <-pw.stop:
			return
		default:
		}
		if err != nil {
			pw.setStatus("Sample failed: "+err.Error(), true)
			if !pw.sess.Alive() {
				pw.setStatus("The pulse connection was lost: close this window and open the pulse again", true)
				pw.paused.Store(true)
			}
			return
		}
		s, perr := pulse.ParseSample(res, at)
		if perr != nil {
			pw.setStatus(perr.Error(), true)
			return
		}
		if pw.paused.Load() {
			return
		}
		p := pulse.Compute(pw.prev, s)
		pw.prev = &s
		pw.hist.Add(p)
		pw.redraw()
		note := ""
		if !s.AllStats {
			note = " · only your own sessions are visible (needs pg_read_all_stats)"
		}
		pw.setStatus("Updated "+at.Format("15:04:05")+" · its own read-only connection · click a tile to look deeper"+note, false)
	})
}

// redraw updates every tile from the newest point.
func (pw *pulseWindow) redraw() {
	last, ok := pw.hist.Last()
	if !ok {
		return
	}
	worst := pulse.Normal
	for i, t := range pw.tiles {
		big, detail, lvl := pulse.Show(i, last)
		t.big.Text = big
		switch lvl {
		case pulse.Warn:
			t.big.Color = themeColor(theme.ColorNameWarning)
		case pulse.Crit:
			t.big.Color = themeColor(theme.ColorNameError)
		default:
			t.big.Color = themeColor(theme.ColorNameForeground)
		}
		if lvl > worst {
			worst = lvl
		}
		t.big.Refresh()
		t.detail.SetText(detail)
		t.spark.Refresh()
	}
	if worst == pulse.Crit {
		pw.mascot.set(nibbler.Shock)
	}
}

func (pw *pulseWindow) setStatus(s string, danger bool) {
	pw.status.Importance = widget.MediumImportance
	if danger {
		pw.status.Importance = widget.DangerImportance
	}
	pw.status.SetText(s)
}

func (pw *pulseWindow) close() {
	select {
	case <-pw.stop:
		return
	default:
	}
	close(pw.stop)
	if pw.sess != nil {
		go pw.sess.Close(context.Background())
	}
	pw.mascot.stopAnim()
	pw.u.pulse = nil
}

// lookAtPath opens a query by its path in the main window: from the query
// library (also when it was moved: found by name), or else the query of that
// name from the built-in starter library, run in the SQL tab.
func (u *appUI) lookAtPath(path string) {
	u.w.RequestFocus()
	if n := u.lib.Locate(path); n != nil {
		u.reveal(n)
		u.openQuery(n)
		return
	}
	if u.showBuiltin() {
		if n := u.builtin.Locate(path); n != nil {
			u.reveal(n) // in the Built-in branch of the tree
			u.openQuery(n)
			return
		}
	}
	if n := querylib.Starter().Locate(path); n != nil {
		u.reveal(n)
		u.openQuery(n)
		return
	}
	u.setStatus("No query \"" + path + "\" in the query library")
}

// tapArea is an invisible layer that makes a tile clickable (with a hand cursor).
type tapArea struct {
	widget.BaseWidget
	onTap func()
}

func newTapArea(onTap func()) *tapArea {
	t := &tapArea{onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *tapArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (t *tapArea) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

func (t *tapArea) Cursor() desktop.Cursor { return desktop.PointerCursor }
