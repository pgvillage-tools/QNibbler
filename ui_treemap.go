package main

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/config"
	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
	"QNibbler/internal/treemap"
)

// Storage treemap: a separate window with the tables of the database as
// blocks sized by their disk space, grouped per schema, coloured by their
// share of dead rows or by the share of their size in indexes (Colour by). Read on its own read-only connection; sizes change
// slowly, so it reads once and on Refresh. Click a schema (or a block of
// smaller tables), or pick it in the Schema selector, to zoom in. Right-click a table for Copy name
// and Indexes of this table.

type storageWindow struct {
	u         *appUI
	w         fyne.Window
	sess      *pg.Session
	tables    []*treemap.Table
	schema    string // the schema zoomed into, "" for all
	top       int
	view      *mapView
	summary   *widget.Label
	info      *widget.Label
	status    *widget.Label
	schemas   *widget.Select    // All schemas, then each schema largest first
	choice    map[string]string // the text of a choice → the schema ("" for all)
	setting   bool              // the window itself sets the selector: no zoom
	schemaBox *fyne.Container   // gives the selector the width of its longest choice
	refresh   *widget.Button
	mascot    *mascot
	stop      chan struct{}
	panel     *widget.PopUp   // the information panel of a table (zoomed into a schema)
	panelOf   *treemap.Table  // the table the panel shows
	colourBy  *widget.Select  // Dead rows or Index share
	colour    treemap.Colour  // what colours the blocks now
	legend    *fyne.Container // the explanation of the colours
}

const (
	colourDead  = "Dead rows"
	colourIndex = "Index share"
)

// storageColour is the colouring by dead rows, or by index share with the
// limits of the settings.
func storageColour(cfg config.Config, byIndex bool) treemap.Colour {
	if !byIndex {
		return treemap.Colour{}
	}
	return treemap.Colour{ByIndex: true, Warn: float64(cfg.IndexWarnPct), Crit: float64(cfg.IndexCritPct),
		MinBytes: int64(cfg.IndexMinMB) << 20}
}

// openStorage opens the Storage treemap window (or brings it to the front).
func (u *appUI) openStorage() {
	if u.storage != nil {
		u.storage.w.RequestFocus()
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	params := u.sess.Params()
	params.ReadOnly = true
	sw := &storageWindow{u: u, top: 200, stop: make(chan struct{})}
	name := params.Label()
	if u.connProfile != nil {
		name = u.connProfile.Name
	}
	sw.w = u.a.NewWindow("Storage – " + name)
	sw.w.SetIcon(appIcon)
	sw.w.SetContent(sw.build())
	sw.w.Resize(fyne.NewSize(1100, 720))
	sw.w.SetOnClosed(sw.close)
	u.storage = sw
	sw.w.Show()
	sw.status.SetText("Connecting a separate read-only connection…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sess, err := pg.Connect(ctx, params)
		fyne.Do(func() {
			if err != nil {
				sw.status.SetText("Could not connect: " + err.Error())
				sw.mascot.set(nibbler.Shock)
				return
			}
			select {
			case <-sw.stop:
				go sess.Close(context.Background())
				return
			default:
			}
			sw.sess = sess
			sw.load()
		})
	}()
}

// closeStorage closes the Storage window (disconnect, other server).
func (u *appUI) closeStorage() {
	if u.storage != nil {
		u.storage.w.Close()
	}
}

func (sw *storageWindow) build() fyne.CanvasObject {
	top := widget.NewSelect([]string{"Largest 100", "Largest 200", "Largest 500", "All tables"}, func(s string) {
		sw.top = 0
		fmt.Sscanf(s, "Largest %d", &sw.top)
		sw.show()
	})
	top.SetSelected("Largest 200")
	sw.schemas = widget.NewSelect([]string{allSchemas}, func(c string) {
		if !sw.setting {
			sw.zoom(sw.choice[c])
		}
	})
	sw.choice = map[string]string{allSchemas: ""}
	sw.setting = true
	sw.schemas.SetSelected(allSchemas)
	sw.setting = false
	sw.legend = container.NewHBox()
	sw.colourBy = widget.NewSelect([]string{colourDead, colourIndex}, func(c string) {
		if !sw.setting {
			sw.setColour(c == colourIndex)
		}
	})
	sw.colour = storageColour(sw.u.cfg, sw.u.cfg.StorageByIndexAtStart())
	sw.setting = true
	if sw.colour.ByIndex {
		sw.colourBy.SetSelected(colourIndex)
	} else {
		sw.colourBy.SetSelected(colourDead)
	}
	sw.setting = false
	sw.fillLegend()
	sw.refresh = widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), sw.load)
	sw.refresh.Disable()
	sw.schemaBox = container.NewGridWrap(fyne.NewSize(200, sw.schemas.MinSize().Height), sw.schemas)
	bar := container.NewHBox(widget.NewLabel("Schema"), sw.schemaBox, widget.NewLabel("Show"), top,
		widget.NewLabel("Colour by"), sw.colourBy, layout.NewSpacer(), sw.refresh)

	sw.summary = widget.NewLabelWithStyle("Reading the tables…", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sw.view = newMapView(sw)
	sw.info = widget.NewLabel("Point at a block to see its sizes; click a schema or pick it above to zoom in, then click a table for its details; right-click a table for more.")
	sw.info.Truncation = fyne.TextTruncateEllipsis
	sw.status = widget.NewLabel("")
	sw.status.Truncation = fyne.TextTruncateEllipsis
	sw.mascot = newMascot()

	bottom := container.NewVBox(sw.info, sw.legend,
		container.NewBorder(nil, nil, container.NewCenter(sw.mascot.img), nil, sw.status))
	return container.NewBorder(container.NewVBox(bar, sw.summary), bottom, nil, nil, sw.view)
}

// fillLegend explains the colours of the current colouring, with its limits.
func (sw *storageWindow) fillLegend() {
	title, good, warn, crit := sw.colour.Legend()
	items := []fyne.CanvasObject{widget.NewLabel(title),
		legendItem(treemap.Good, good),
		legendItem(treemap.Warn, warn),
		legendItem(treemap.Crit, crit)}
	if !sw.colour.ByIndex {
		items = append(items, legendItem(treemap.Unknown, "no statistics"))
	}
	items = append(items, legendItem(treemap.Other, "smaller tables together"))
	sw.legend.Objects = items
	sw.legend.Refresh()
}

// setColour colours the map by dead rows or by index share; the schema
// selector counts the orange and red tables of that colouring.
func (sw *storageWindow) setColour(byIndex bool) {
	sw.colour = storageColour(sw.u.cfg, byIndex)
	sw.fillLegend()
	if sw.tables != nil {
		sw.fillSchemas()
	}
	sw.show()
}

// settingsChanged takes new limits of the index share from File › Settings…;
// the colouring chosen in the window stays.
func (sw *storageWindow) settingsChanged() {
	sw.setColour(sw.colour.ByIndex)
}

func legendItem(l treemap.Level, text string) fyne.CanvasObject {
	sq := canvas.NewRectangle(levelColor(l))
	sq.StrokeColor = themeColor(theme.ColorNameForeground)
	sq.StrokeWidth = 0.5
	sq.SetMinSize(fyne.NewSize(14, 14))
	return container.NewHBox(container.NewCenter(sq), widget.NewLabel(text))
}

// levelColor is the fill of a block: the theme's green, orange or red, light
// enough to read the text on it, in light and dark mode.
func levelColor(l treemap.Level) color.Color {
	var c color.NRGBA
	switch l {
	case treemap.Good:
		c = toNRGBA(themeColor(theme.ColorNameSuccess))
	case treemap.Warn:
		c = toNRGBA(themeColor(theme.ColorNameWarning))
	case treemap.Crit:
		c = toNRGBA(themeColor(theme.ColorNameError))
	case treemap.Other:
		return color.NRGBA{R: 128, G: 128, B: 128, A: 40}
	default:
		return color.NRGBA{R: 128, G: 128, B: 128, A: 90}
	}
	c.A = 120
	return c
}

func (sw *storageWindow) load() {
	if sw.sess == nil {
		return
	}
	sw.refresh.Disable()
	sw.status.SetText("Reading the sizes of the tables…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := sw.sess.Run(ctx, treemap.SQL, 1000000)
		at := time.Now()
		fyne.Do(func() {
			select {
			case <-sw.stop:
				return
			default:
			}
			sw.refresh.Enable()
			if err != nil {
				sw.status.SetText("Reading failed: " + err.Error())
				sw.mascot.set(nibbler.Shock)
				if !sw.sess.Alive() {
					sw.status.SetText("The storage connection was lost: close this window and open it again")
					sw.refresh.Disable()
				}
				return
			}
			tables, perr := treemap.Parse(res)
			if perr != nil {
				sw.status.SetText(perr.Error())
				return
			}
			sw.tables = tables
			sw.fillSchemas()
			if sw.schema != "" && !hasSchema(tables, sw.schema) {
				sw.schema = ""
			}
			sw.show()
			sw.mascot.set(nibbler.Hop)
			sw.status.SetText("Read " + at.Format("15:04:05") + " · database " + sw.sess.Params().Database +
				" · its own read-only connection · sizes include indexes and TOAST")
		})
	}()
}

func hasSchema(tables []*treemap.Table, schema string) bool {
	for _, t := range tables {
		if t.Schema == schema {
			return true
		}
	}
	return false
}

// show builds the map of what is chosen and draws it.
func (sw *storageWindow) show() {
	if sw.summary == nil || sw.view == nil {
		return // still building the window
	}
	sw.hidePanel() // the map changes: the panel would point at nothing
	m := treemap.BuildBy(sw.tables, sw.top, sw.schema, sw.colour)
	sw.view.setMap(m)
	if len(m.Groups) == 0 && sw.tables != nil {
		sw.summary.SetText("No tables with data in this database")
	} else if sw.tables != nil {
		sw.summary.SetText(m.Summary(sw.schema))
	}
	sw.setting = true
	for c, name := range sw.choice {
		if name == sw.schema && sw.schemas.Selected != c {
			sw.schemas.SetSelected(c)
		}
	}
	sw.setting = false
}

const allSchemas = "All schemas"

// fillSchemas puts the schemas of the database in the selector, largest first,
// with their size and how many orange and red tables they have.
func (sw *storageWindow) fillSchemas() {
	opts := []string{allSchemas}
	sw.choice = map[string]string{allSchemas: ""}
	for _, sc := range treemap.SchemasBy(sw.tables, sw.colour) {
		c := sc.Choice()
		opts = append(opts, c)
		sw.choice[c] = sc.Name
	}
	// as wide as the longest choice, so "· 1 red" is never cut off
	w := float32(160)
	for _, o := range opts {
		if tw := fyne.MeasureText(o, theme.TextSize(), fyne.TextStyle{}).Width; tw > w {
			w = tw
		}
	}
	w += theme.IconInlineSize() + 4*theme.InnerPadding()
	if w > 700 {
		w = 700
	}
	sw.schemaBox.Layout = layout.NewGridWrapLayout(fyne.NewSize(w, sw.schemas.MinSize().Height))
	sw.schemaBox.Refresh()
	if c := sw.w.Content(); c != nil {
		c.Refresh() // the top bar lays out again with the new width
	}
	sw.setting = true
	sw.schemas.Options = opts
	sw.schemas.Selected = "" // set again by show()
	sw.schemas.Refresh()
	sw.setting = false
}

func (sw *storageWindow) zoom(schema string) {
	sw.schema = schema
	sw.show()
}

func (sw *storageWindow) showMenu(b *treemap.Block, at fyne.Position) {
	if b.Table == nil {
		return
	}
	t := b.Table
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("Copy name ("+t.FullName()+")", func() { sw.w.Clipboard().SetContent(t.FullName()) }),
		fyne.NewMenuItem("Indexes of this table", func() { sw.u.showTableIndexes(t.Schema, t.Name) }),
	}
	if sw.schema == "" {
		items = append(items, fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Zoom into schema "+t.Schema, func() { sw.zoom(t.Schema) }))
	} else {
		items = append(items, fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Back to all schemas", func() { sw.zoom("") }))
	}
	widget.NewPopUpMenu(fyne.NewMenu("", items...), sw.w.Canvas()).ShowAtPosition(at)
}

// togglePanel opens the information panel of a table next to the mouse, or
// closes it when it already shows that table.
func (sw *storageWindow) togglePanel(t *treemap.Table, at fyne.Position) {
	if sw.panel != nil && sw.panel.Visible() && sw.panelOf == t {
		sw.hidePanel()
		return
	}
	sw.hidePanel()
	form := container.New(layout.NewFormLayout())
	for _, f := range t.Fields() {
		form.Add(widget.NewLabelWithStyle(f.Name, fyne.TextAlignTrailing, fyne.TextStyle{Bold: true}))
		val := widget.NewLabel(f.Value)
		if f.Name == "Dead rows" && !sw.colour.ByIndex || f.Name == "Index share" && sw.colour.ByIndex {
			switch t.LevelBy(sw.colour) {
			case treemap.Crit:
				val.Importance = widget.DangerImportance
			case treemap.Warn:
				val.Importance = widget.WarningImportance
			}
		}
		form.Add(val)
	}
	title := widget.NewLabelWithStyle(t.FullName(), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	hint := widget.NewLabel("Click again to close")
	hint.Importance = widget.LowImportance
	content := container.NewVBox(title, widget.NewSeparator(),
		container.NewThemeOverride(form, newCompactTheme()), hint)
	pop := widget.NewPopUp(content, sw.w.Canvas())
	// next to the mouse, but inside the window
	size, win := content.MinSize(), sw.w.Canvas().Size()
	pos := fyne.NewPos(at.X+12, at.Y+12)
	if pos.X+size.Width > win.Width-8 {
		pos.X = at.X - size.Width - 12
	}
	if pos.Y+size.Height > win.Height-8 {
		pos.Y = win.Height - size.Height - 8
	}
	if pos.X < 8 {
		pos.X = 8
	}
	if pos.Y < 8 {
		pos.Y = 8
	}
	pop.ShowAtPosition(pos)
	sw.panel, sw.panelOf = pop, t
}

func (sw *storageWindow) hidePanel() {
	if sw.panel != nil {
		sw.panel.Hide()
		sw.panel, sw.panelOf = nil, nil
	}
}

func (sw *storageWindow) close() {
	select {
	case <-sw.stop:
		return
	default:
	}
	close(sw.stop)
	if sw.sess != nil {
		go sw.sess.Close(context.Background())
	}
	sw.mascot.stopAnim()
	sw.u.storage = nil
}

// showTableIndexes puts a query for the indexes of a table in the SQL tab of
// the main window and runs it.
func (u *appUI) showTableIndexes(schema, table string) {
	lit := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	sql := "select indexrelname as index_name,\n" +
		"       pg_size_pretty(pg_relation_size(indexrelid)) as size,\n" +
		"       idx_scan as scans,\n" +
		"       pg_get_indexdef(indexrelid) as definition\n" +
		"from pg_stat_user_indexes\n" +
		"where schemaname = " + lit(schema) + " and relname = " + lit(table) + "\n" +
		"order by pg_relation_size(indexrelid) desc"
	u.current = nil
	u.tree.UnselectAll()
	u.editor.SetText(sql)
	u.queryTitle.SetText("Indexes of " + schema + "." + table)
	u.queryDesc.SetText("From the Storage treemap: the indexes of this table, largest first, with how often they were used.")
	u.w.RequestFocus()
	u.runEditor()
}

// mapView draws the treemap: the schemas as framed areas with their name, the
// tables as coloured blocks with their name and size when they fit.
type mapView struct {
	widget.BaseWidget
	sw    *storageWindow
	m     *treemap.Map
	hover *treemap.Block
	size  fyne.Size
}

func newMapView(sw *storageWindow) *mapView {
	v := &mapView{sw: sw}
	v.ExtendBaseWidget(v)
	return v
}

func (v *mapView) setMap(m *treemap.Map) {
	v.m = m
	v.hover = nil
	v.size = fyne.Size{}
	v.Refresh()
}

const (
	mapHead = 22 // height of a schema's name strip
	mapGap  = 3  // space between a schema's frame and its blocks
)

func (v *mapView) blockAt(p fyne.Position) (*treemap.Group, *treemap.Block) {
	if v.m == nil {
		return nil, nil
	}
	x, y := float64(p.X), float64(p.Y)
	for _, g := range v.m.Groups {
		if !g.Rect.Contains(x, y) {
			continue
		}
		for _, b := range g.Blocks {
			if b.Rect.Contains(x, y) {
				return g, b
			}
		}
		return g, nil
	}
	return nil, nil
}

func (v *mapView) MouseIn(e *desktop.MouseEvent) { v.MouseMoved(e) }

func (v *mapView) MouseMoved(e *desktop.MouseEvent) {
	g, b := v.blockAt(e.Position)
	if b == v.hover {
		return
	}
	v.hover = b
	switch {
	case b != nil:
		v.sw.info.SetText(b.Info())
	case g != nil:
		text := fmt.Sprintf("Schema %s · %s in %d tables", g.Schema, treemap.Size(g.Bytes), g.Tables)
		if v.sw.schema == "" {
			text += " · click to zoom in"
		}
		v.sw.info.SetText(text)
	}
	v.Refresh()
}

func (v *mapView) MouseOut() {
	if v.hover != nil {
		v.hover = nil
		v.Refresh()
	}
}

func (v *mapView) Tapped(e *fyne.PointEvent) {
	g, b := v.blockAt(e.Position)
	if g == nil {
		return
	}
	if v.sw.schema == "" || (b != nil && b.Table == nil) {
		v.sw.zoom(g.Schema) // a schema, or its smaller tables: the schema on its own
		return
	}
	if b != nil {
		v.sw.togglePanel(b.Table, e.AbsolutePosition) // zoomed in: a table's information
	}
}

func (v *mapView) TappedSecondary(e *fyne.PointEvent) {
	if _, b := v.blockAt(e.Position); b != nil {
		v.sw.showMenu(b, e.AbsolutePosition)
	}
}

func (v *mapView) MinSize() fyne.Size { return fyne.NewSize(300, 200) }

func (v *mapView) CreateRenderer() fyne.WidgetRenderer {
	return &mapRenderer{v: v}
}

type mapRenderer struct {
	v    *mapView
	objs []fyne.CanvasObject
}

func (r *mapRenderer) Layout(size fyne.Size) {
	if size != r.v.size {
		r.v.size = size
		r.rebuild()
	}
}

func (r *mapRenderer) MinSize() fyne.Size           { return r.v.MinSize() }
func (r *mapRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *mapRenderer) Destroy()                     {}

func (r *mapRenderer) Refresh() {
	r.rebuild()
	canvas.Refresh(r.v)
}

// rebuild lays the map out in the current size and makes the shapes.
func (r *mapRenderer) rebuild() {
	v := r.v
	r.objs = r.objs[:0]
	size := v.Size()
	if v.m == nil || size.Width < 10 || size.Height < 10 {
		return
	}
	v.m.Layout(treemap.Rect{W: float64(size.Width), H: float64(size.Height)}, mapHead, mapGap)
	fg := themeColor(theme.ColorNameForeground)
	bg := themeColor(theme.ColorNameBackground)
	frame := themeColor(theme.ColorNameSeparator)
	textSize := theme.TextSize() * 0.9
	for _, g := range v.m.Groups {
		gr := g.Rect
		box := canvas.NewRectangle(color.Transparent)
		box.StrokeColor = frame
		box.StrokeWidth = 1
		place(box, gr.Inset(1))
		r.objs = append(r.objs, box)
		if gr.H > 3*mapHead && gr.W > 40 {
			title := canvas.NewText(fitText(g.Schema+" · "+treemap.Size(g.Bytes), gr.W-8, textSize, true), fg)
			title.TextStyle = fyne.TextStyle{Bold: true}
			title.TextSize = textSize
			title.Move(fyne.NewPos(float32(gr.X+mapGap+2), float32(gr.Y+3)))
			r.objs = append(r.objs, title)
		}
		for _, b := range g.Blocks {
			br := b.Rect
			if br.W < 1 || br.H < 1 {
				continue
			}
			rect := canvas.NewRectangle(levelColor(b.Level()))
			rect.StrokeColor = bg
			rect.StrokeWidth = 1
			if b == v.hover {
				rect.StrokeColor = fg
				rect.StrokeWidth = 2
			}
			place(rect, br)
			r.objs = append(r.objs, rect)
			// name, and the size under it when there is room
			lineH := float64(fyne.MeasureText("Mg", textSize, fyne.TextStyle{}).Height)
			if br.H >= lineH+4 && br.W >= 30 {
				name := canvas.NewText(fitText(b.Label(), br.W-8, textSize, false), fg)
				name.TextSize = textSize
				name.Move(fyne.NewPos(float32(br.X+4), float32(br.Y+2)))
				r.objs = append(r.objs, name)
				if br.H >= 2*lineH+6 {
					sz := canvas.NewText(fitText(treemap.Size(b.Bytes), br.W-8, textSize, false), fg)
					sz.TextSize = textSize
					sz.Move(fyne.NewPos(float32(br.X+4), float32(br.Y+2+lineH)))
					r.objs = append(r.objs, sz)
				}
			}
		}
	}
}

func place(o fyne.CanvasObject, rc treemap.Rect) {
	o.Move(fyne.NewPos(float32(rc.X), float32(rc.Y)))
	o.Resize(fyne.NewSize(float32(rc.W), float32(rc.H)))
}

// fitText shortens s with "…" until it fits in width pixels ("" if nothing fits).
func fitText(s string, width float64, size float32, bold bool) string {
	style := fyne.TextStyle{Bold: bold}
	if float64(fyne.MeasureText(s, size, style).Width) <= width {
		return s
	}
	rs := []rune(s)
	for n := len(rs) - 1; n > 0; n-- {
		t := string(rs[:n]) + "…"
		if float64(fyne.MeasureText(t, size, style).Width) <= width {
			return t
		}
	}
	return ""
}

var (
	_ desktop.Hoverable      = (*mapView)(nil)
	_ fyne.Tappable          = (*mapView)(nil)
	_ fyne.SecondaryTappable = (*mapView)(nil)
	_ fyne.WidgetRenderer    = (*mapRenderer)(nil)
)
