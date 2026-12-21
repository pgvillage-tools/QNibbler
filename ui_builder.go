package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/params"
	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
	"QNibbler/internal/resultset"
	"QNibbler/internal/status"
)

// The Report builder (Report > Report builder…): a window to make reports
// from the query library. On the left the reports (the built-in ones first,
// read-only: Duplicate to change one), in the middle the chapters and their
// queries, on the right what is selected: the report's title, subtitle and
// introduction, a chapter's title and introduction, or how a query is shown
// (table, chart or both; rows; its own title; its own status rule).
//
// Every change goes to reports.json in the data folder: structural changes
// at once, typed text when the selection changes, on Save and on closing.

const (
	showTableChoice = "Table"
	showChartChoice = "Chart"
	showBothChoice  = "Both"
	statusFromQuery = "From the query"
	statusOwn       = "Own rule in this report"
)

type reportBuilder struct {
	u     *appUI
	w     fyne.Window
	specs *report.Specs  // your reports (reports.json)
	all   []*report.Spec // the built-in reports, then yours
	cur   *report.Spec
	sel   string // tree selection: "" (the report), "c<i>" or "c<i>/<j>"
	dirty bool
	// commit puts what is still pending in the property panel (an own status
	// rule) into the report; nil when nothing is pending.
	commit func() error

	list                           *widget.List
	tree                           *widget.Tree
	props                          *fyne.Container
	status                         *widget.Label
	newBtn, dupBtn, renBtn, delBtn *widget.Button
	chapBtn, addBtn, remBtn        *widget.Button
	upBtn, downBtn, saveBtn        *widget.Button
	exportBtn                      *widget.Button
}

func (u *appUI) openReportBuilder() {
	if u.builder != nil {
		u.builder.w.RequestFocus()
		return
	}
	specs := u.loadReports()
	if specs == nil {
		return // the error is shown
	}
	b := &reportBuilder{u: u, specs: specs}
	b.w = u.a.NewWindow("Report builder")
	b.w.SetIcon(appIcon)
	b.w.SetContent(b.build())
	b.w.Resize(fyne.NewSize(1200, 720))
	b.w.SetCloseIntercept(func() {
		if err := b.save(); err != nil && !errors.Is(err, errKeepOpen) {
			dialog.ShowError(err, u.w)
		} else if errors.Is(err, errKeepOpen) {
			return
		}
		u.builder = nil
		b.w.Close()
	})
	u.builder = b
	b.reload()
	b.list.Select(0)
	b.w.Show()
}

// errKeepOpen: saving needs an answer first (the file changed on disk).
var errKeepOpen = errors.New("waiting for an answer")

func (b *reportBuilder) look() report.Lookup { return b.u.reportLookup() }

// reload rebuilds the list of reports from the templates and the file.
func (b *reportBuilder) reload() {
	b.all = append(report.Templates(), b.specs.Reports...)
	b.list.Refresh()
}

func (b *reportBuilder) build() fyne.CanvasObject {
	b.list = widget.NewList(
		func() int { return len(b.all) },
		func() fyne.CanvasObject { return widget.NewLabel("report name") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			sp := b.all[i]
			l.SetText(sp.Title)
			if sp.Builtin {
				l.SetText(sp.Title + " (built-in)")
			}
			l.TextStyle = fyne.TextStyle{Italic: sp.Builtin}
			l.Truncation = fyne.TextTruncateEllipsis
		})
	b.list.OnSelected = func(i widget.ListItemID) {
		if b.cur == b.all[i] {
			return
		}
		if err := b.save(); err != nil {
			b.selectSpec(b.cur)
			b.showErr(err)
			return
		}
		b.cur = b.all[i]
		b.sel = ""
		b.tree.UnselectAll()
		b.tree.Refresh()
		b.tree.OpenAllBranches()
		b.showProps()
		b.buttons()
	}
	b.newBtn = widget.NewButtonWithIcon("New", theme.ContentAddIcon(), b.newReport)
	b.dupBtn = widget.NewButtonWithIcon("Duplicate", theme.ContentCopyIcon(), b.duplicate)
	b.renBtn = widget.NewButton("Rename", b.rename)
	b.delBtn = widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), b.deleteReport)
	left := container.NewBorder(widget.NewLabelWithStyle("Reports", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(2, b.newBtn, b.dupBtn, b.renBtn, b.delBtn), nil, nil, b.list)

	b.tree = widget.NewTree(b.childIDs, b.isBranch,
		func(branch bool) fyne.CanvasObject { return widget.NewLabel("chapter or query") },
		func(id widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			l.Truncation = fyne.TextTruncateEllipsis
			l.SetText(b.label(id))
		})
	b.tree.OnSelected = func(id widget.TreeNodeID) {
		if id == b.sel {
			return
		}
		if err := b.save(); err != nil {
			b.showErr(err)
		}
		b.sel = id
		b.showProps()
		b.buttons()
	}
	b.chapBtn = widget.NewButtonWithIcon("Chapter", theme.ContentAddIcon(), b.addChapter)
	b.addBtn = widget.NewButtonWithIcon("Add queries…", theme.ListIcon(), b.addQueries)
	b.remBtn = widget.NewButtonWithIcon("Remove", theme.ContentRemoveIcon(), b.remove)
	b.upBtn = widget.NewButtonWithIcon("", theme.MoveUpIcon(), func() { b.move(-1) })
	b.downBtn = widget.NewButtonWithIcon("", theme.MoveDownIcon(), func() { b.move(1) })
	reportBtn := widget.NewButton("Report settings", func() {
		if err := b.save(); err != nil {
			b.showErr(err)
		}
		b.tree.UnselectAll()
		b.sel = ""
		b.showProps()
		b.buttons()
	})
	middle := container.NewBorder(
		container.NewHBox(widget.NewLabelWithStyle("Chapters and queries", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			layout.NewSpacer(), reportBtn),
		container.NewHBox(b.chapBtn, b.addBtn, b.remBtn, b.upBtn, b.downBtn), nil, nil, b.tree)

	b.props = container.NewStack()
	b.status = widget.NewLabel("")
	b.status.Truncation = fyne.TextTruncateEllipsis
	b.saveBtn = widget.NewButtonWithIcon("Save", theme.DocumentSaveIcon(), func() {
		if err := b.save(); err != nil {
			b.showErr(err)
		}
	})
	runBtn := widget.NewButtonWithIcon("Run report…", theme.MediaPlayIcon(), b.run)
	runBtn.Importance = widget.HighImportance
	b.exportBtn = widget.NewButtonWithIcon("Export…", theme.UploadIcon(), b.export)
	bottom := container.NewBorder(nil, nil, nil, container.NewHBox(b.exportBtn, b.saveBtn, runBtn), b.status)

	inner := container.NewHSplit(middle, container.NewPadded(b.props))
	inner.Offset = 0.45
	split := container.NewHSplit(left, inner)
	split.Offset = 0.2
	return container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), bottom), nil, nil, split)
}

// --- the tree of chapters and queries

func chapterID(i int) string  { return "c" + strconv.Itoa(i) }
func entryID(i, j int) string { return chapterID(i) + "/" + strconv.Itoa(j) }
func (b *reportBuilder) isBranch(id widget.TreeNodeID) bool {
	return id == "" || !strings.Contains(id, "/")
}

// parseID gives the chapter and entry of a tree id (-1 when there is none).
func parseID(id string) (ch, en int) {
	ch, en = -1, -1
	if !strings.HasPrefix(id, "c") {
		return
	}
	parts := strings.SplitN(id[1:], "/", 2)
	if n, err := strconv.Atoi(parts[0]); err == nil {
		ch = n
	}
	if len(parts) == 2 {
		if n, err := strconv.Atoi(parts[1]); err == nil {
			en = n
		}
	}
	return
}

func (b *reportBuilder) childIDs(id widget.TreeNodeID) []widget.TreeNodeID {
	if b.cur == nil {
		return nil
	}
	var out []string
	if id == "" {
		for i := range b.cur.Chapters {
			out = append(out, chapterID(i))
		}
		return out
	}
	ch, en := parseID(id)
	if en >= 0 || ch < 0 || ch >= len(b.cur.Chapters) {
		return nil
	}
	for j := range b.cur.Chapters[ch].Queries {
		out = append(out, entryID(ch, j))
	}
	return out
}

// chapter and entry give what a tree id points at (nil when nothing).
func (b *reportBuilder) chapter(id string) *report.Chapter {
	ch, _ := parseID(id)
	if b.cur == nil || ch < 0 || ch >= len(b.cur.Chapters) {
		return nil
	}
	return b.cur.Chapters[ch]
}

func (b *reportBuilder) entry(id string) *report.Entry {
	c := b.chapter(id)
	_, en := parseID(id)
	if c == nil || en < 0 || en >= len(c.Queries) {
		return nil
	}
	return c.Queries[en]
}

// entryLabel: the title shown in the report, with what is shown.
func entryLabel(e *report.Entry, n *querylib.Node) string {
	if n == nil {
		t := "Removed query"
		if e.Title != "" {
			t = e.Title
		}
		return "⚠ " + t + " (no longer in the library)"
	}
	t := n.Name
	if e.Title != "" {
		t = e.Title
	}
	var notes []string
	if len(params.Names(n.SQL)) > 0 {
		notes = append(notes, "needs a master row: cannot run")
	}
	switch {
	case n.Graph() == "":
	case e.Show == report.ShowTable:
		notes = append(notes, "table")
	case e.Show == report.ShowChart:
		notes = append(notes, "chart")
	}
	if e.Rows > 0 {
		notes = append(notes, countWord(e.Rows, "row", "rows"))
	}
	if e.Status != nil {
		notes = append(notes, "own status")
	}
	if len(notes) > 0 {
		return t + "  · " + strings.Join(notes, " · ")
	}
	return t
}

func (b *reportBuilder) label(id string) string {
	ch, en := parseID(id)
	c := b.chapter(id)
	if c == nil {
		return ""
	}
	if en < 0 {
		return fmt.Sprintf("%d. %s", ch+1, c.Title)
	}
	e := b.entry(id)
	if e == nil {
		return ""
	}
	n, _ := b.look()(e.Query)
	return entryLabel(e, n)
}

// --- buttons and saving

func (b *reportBuilder) buttons() {
	ro := b.cur == nil || b.cur.Builtin
	set := func(btn *widget.Button, on bool) {
		if on {
			btn.Enable()
		} else {
			btn.Disable()
		}
	}
	set(b.dupBtn, b.cur != nil)
	set(b.renBtn, !ro)
	set(b.delBtn, !ro)
	set(b.chapBtn, !ro)
	set(b.addBtn, !ro)
	set(b.remBtn, !ro && b.sel != "")
	set(b.upBtn, !ro && b.sel != "")
	set(b.downBtn, !ro && b.sel != "")
	set(b.saveBtn, !ro)
	set(b.exportBtn, b.cur != nil) // built-in reports too
	switch {
	case b.cur == nil:
		b.status.SetText("")
	case b.cur.Builtin:
		b.status.SetText("A built-in report: Duplicate it to make your own version.")
	default:
		b.status.SetText(fmt.Sprintf("%s, %s · saved in %s", countWord(len(b.cur.Chapters), "chapter", "chapters"), countWord(b.cur.QueryCount(), "query", "queries"), shortPath(b.specs.Path())))
	}
}

func (b *reportBuilder) showErr(err error) {
	if err != nil && !errors.Is(err, errKeepOpen) {
		dialog.ShowError(err, b.w)
	}
}

// changed marks the report changed and shows it.
func (b *reportBuilder) changed() {
	b.dirty = true
	b.tree.Refresh()
	b.list.Refresh()
	b.buttons()
}

// save commits the property panel and writes the file when something changed.
// When the file was changed outside QNibbler, it asks first (errKeepOpen).
func (b *reportBuilder) save() error {
	if b.commit != nil {
		if err := b.commit(); err != nil {
			return err
		}
	}
	if !b.dirty {
		return nil
	}
	err := b.specs.Save(false)
	if errors.Is(err, report.ErrReportsChanged) {
		d := dialog.NewConfirm("Reports changed",
			"The report file was changed outside this window since it was opened:\n"+b.specs.Path()+"\n\n"+
				"Overwrite it with the reports here, or load the file again (your changes here are lost)?",
			func(overwrite bool) {
				if overwrite {
					b.dirty = true
					if err := b.specs.Save(true); err != nil {
						dialog.ShowError(err, b.w)
						return
					}
					b.dirty = false
					b.status.SetText("Saved")
					return
				}
				s := b.u.loadReports()
				if s == nil {
					return
				}
				b.specs, b.cur, b.sel, b.dirty, b.commit = s, nil, "", false, nil
				b.reload()
				b.list.UnselectAll()
				b.list.Select(0)
			}, b.w)
		d.SetConfirmText("Overwrite")
		d.SetDismissText("Load the file")
		d.Show()
		return errKeepOpen
	}
	if err != nil {
		return err
	}
	b.dirty = false
	return nil
}

// autosave writes typed values (titles, show, rows) at once, so a report
// run from the main window has them too. It stays quiet: a file changed
// elsewhere is left to the next Save, which asks. The own status rule is
// written on Save, on selecting something else, on Run and on closing.
func (b *reportBuilder) autosave() {
	if !b.dirty || b.cur == nil || b.cur.Builtin {
		return
	}
	if err := b.specs.Save(false); err == nil {
		b.dirty = false
	}
}

// saveNow is for structural changes: they go to the file at once.
func (b *reportBuilder) saveNow() {
	b.changed()
	if err := b.save(); err != nil {
		b.showErr(err)
	}
	b.buttons()
}

func (b *reportBuilder) selectSpec(sp *report.Spec) {
	for i, x := range b.all {
		if x == sp {
			b.list.Select(i)
			return
		}
	}
}

// --- reports

// askName asks a name; done gets it trimmed and not empty.
func (b *reportBuilder) askName(title, label, initial string, done func(string)) {
	e := widget.NewEntry()
	e.SetText(initial)
	d := dialog.NewForm(title, "OK", "Cancel", []*widget.FormItem{widget.NewFormItem(label, e)}, func(ok bool) {
		if name := strings.TrimSpace(e.Text); ok && name != "" {
			done(name)
		}
	}, b.w)
	d.Resize(fyne.NewSize(480, 0))
	d.Show()
	b.w.Canvas().Focus(e)
}

func (b *reportBuilder) addSpec(sp *report.Spec) {
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	b.specs.Reports = append(b.specs.Reports, sp)
	b.reload()
	b.dirty = true
	if err := b.save(); err != nil {
		b.showErr(err)
	}
	b.selectSpec(sp)
}

func (b *reportBuilder) newReport() {
	b.askName("New report", "Title", "", func(name string) {
		b.addSpec(&report.Spec{Title: name, Chapters: []*report.Chapter{{Title: "Chapter 1"}}})
	})
}

func (b *reportBuilder) duplicate() {
	if b.cur == nil {
		return
	}
	src := b.cur
	b.askName("Duplicate report", "Title", copyTitle(src.Title), func(name string) {
		c := src.Clone()
		c.Title = name
		b.addSpec(c)
	})
}

func (b *reportBuilder) rename() {
	if b.cur == nil || b.cur.Builtin {
		return
	}
	sp := b.cur
	b.askName("Rename report", "Title", sp.Title, func(name string) {
		sp.Title = name
		b.saveNow()
		b.showProps()
	})
}

func (b *reportBuilder) deleteReport() {
	if b.cur == nil || b.cur.Builtin {
		return
	}
	sp := b.cur
	dialog.ShowConfirm("Delete report", fmt.Sprintf("Delete the report %q?\n\nThe queries stay in the library.", sp.Title), func(ok bool) {
		if !ok {
			return
		}
		for i, x := range b.specs.Reports {
			if x == sp {
				b.specs.Reports = append(b.specs.Reports[:i], b.specs.Reports[i+1:]...)
				break
			}
		}
		b.commit = nil
		b.cur = nil
		b.reload()
		b.saveNow()
		b.list.UnselectAll()
		b.list.Select(0)
	}, b.w)
}

// copyTitle is the title offered for a copy: "Health report" → "My health report".
func copyTitle(t string) string {
	r := []rune(t)
	if len(r) == 0 {
		return "My report"
	}
	return "My " + strings.ToLower(string(r[0])) + string(r[1:])
}

// --- chapters and queries

func (b *reportBuilder) addChapter() {
	if b.cur == nil || b.cur.Builtin {
		return
	}
	b.askName("New chapter", "Title", "", func(name string) {
		at := len(b.cur.Chapters)
		if ch, _ := parseID(b.sel); ch >= 0 {
			at = ch + 1
		}
		chs := append([]*report.Chapter{}, b.cur.Chapters[:at]...)
		chs = append(chs, &report.Chapter{Title: name})
		b.cur.Chapters = append(chs, b.cur.Chapters[at:]...)
		b.saveNow()
		b.selectTree(chapterID(at))
	})
}

func (b *reportBuilder) selectTree(id string) {
	b.tree.Refresh()
	b.tree.OpenAllBranches()
	b.tree.Select(id)
	b.tree.ScrollTo(id)
}

func (b *reportBuilder) remove() {
	if b.cur == nil || b.cur.Builtin || b.sel == "" {
		return
	}
	ch, en := parseID(b.sel)
	c := b.chapter(b.sel)
	if c == nil {
		return
	}
	done := func() {
		b.commit = nil
		b.sel = ""
		b.tree.UnselectAll()
		b.saveNow()
		b.showProps()
	}
	if en >= 0 {
		c.Queries = append(c.Queries[:en], c.Queries[en+1:]...)
		done()
		return
	}
	drop := func() {
		b.cur.Chapters = append(b.cur.Chapters[:ch], b.cur.Chapters[ch+1:]...)
		done()
	}
	if len(c.Queries) == 0 {
		drop()
		return
	}
	dialog.ShowConfirm("Remove chapter", fmt.Sprintf("Remove the chapter %q and its %s from this report?\n\nThe queries stay in the library.", c.Title, countWord(len(c.Queries), "query", "queries")),
		func(ok bool) {
			if ok {
				drop()
			}
		}, b.w)
}

func (b *reportBuilder) move(delta int) {
	if b.cur == nil || b.cur.Builtin || b.sel == "" {
		return
	}
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	ch, en := parseID(b.sel)
	if en < 0 {
		to := ch + delta
		if to < 0 || to >= len(b.cur.Chapters) {
			return
		}
		b.cur.Chapters[ch], b.cur.Chapters[to] = b.cur.Chapters[to], b.cur.Chapters[ch]
		b.sel = chapterID(to)
		b.saveNow()
		b.selectTree(b.sel)
		return
	}
	c := b.cur.Chapters[ch]
	to := en + delta
	switch {
	case to >= 0 && to < len(c.Queries):
		c.Queries[en], c.Queries[to] = c.Queries[to], c.Queries[en]
		b.sel = entryID(ch, to)
	case to < 0 && ch > 0: // to the end of the chapter before
		e := c.Queries[en]
		c.Queries = append(c.Queries[:en], c.Queries[en+1:]...)
		prev := b.cur.Chapters[ch-1]
		prev.Queries = append(prev.Queries, e)
		b.sel = entryID(ch-1, len(prev.Queries)-1)
	case to >= len(c.Queries) && ch+1 < len(b.cur.Chapters): // to the top of the next chapter
		e := c.Queries[en]
		c.Queries = append(c.Queries[:en], c.Queries[en+1:]...)
		next := b.cur.Chapters[ch+1]
		next.Queries = append([]*report.Entry{e}, next.Queries...)
		b.sel = entryID(ch+1, 0)
	default:
		return
	}
	b.saveNow()
	b.selectTree(b.sel)
}

// pickItem is a query in the Add queries list.
type pickItem struct {
	node  *querylib.Node
	path  string
	param bool // needs a master row: cannot run in a report
	inUse bool // already in this report
}

// pickItems lists the queries of your library, then the built-in ones.
func (b *reportBuilder) pickItems() []pickItem {
	var out []pickItem
	seen := map[int]bool{}
	add := func(prefix string, l *querylib.Library) {
		if l == nil {
			return
		}
		var walk func(ids []string)
		walk = func(ids []string) {
			for _, id := range ids {
				n := l.Get(id)
				if n.IsFolder() {
					walk(l.ChildIDs(id))
					continue
				}
				if n.QueryID == 0 || seen[n.QueryID] {
					continue
				}
				seen[n.QueryID] = true
				_, used := b.cur.Uses(n.QueryID)
				out = append(out, pickItem{node: n, path: prefix + l.Path(n), param: len(params.Names(n.SQL)) > 0, inUse: used})
			}
		}
		walk(l.ChildIDs(""))
	}
	add("", b.u.lib)
	if b.u.showBuiltin() {
		add("Built-in / ", b.u.builtin)
	}
	return out
}

// filterPicks keeps the items whose path has every word of the search.
func filterPicks(items []pickItem, search string) []pickItem {
	words := strings.Fields(strings.ToLower(search))
	if len(words) == 0 {
		return items
	}
	var out []pickItem
	for _, it := range items {
		p := strings.ToLower(it.path + " " + it.node.Description)
		ok := true
		for _, w := range words {
			if !strings.Contains(p, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func (b *reportBuilder) addQueries() {
	if b.cur == nil || b.cur.Builtin {
		return
	}
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	all := b.pickItems()
	shown := all
	chosen := map[*querylib.Node]bool{}
	var order []*querylib.Node
	count := widget.NewLabel("Tick the queries to add.")
	list := widget.NewList(
		func() int { return len(shown) },
		func() fyne.CanvasObject { return widget.NewCheck("query", nil) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			c := o.(*widget.Check)
			it := shown[i]
			c.OnChanged = nil
			text := it.path
			switch {
			case it.param:
				text += "  (needs a master row: cannot run in a report)"
			case it.inUse:
				text += "  (already in this report)"
			}
			c.Text = text
			c.SetChecked(chosen[it.node])
			if it.param {
				c.Disable()
			} else {
				c.Enable()
			}
			c.OnChanged = func(on bool) {
				if on == chosen[it.node] {
					return
				}
				chosen[it.node] = on
				if on {
					order = append(order, it.node)
				}
				n := 0
				for _, v := range chosen {
					if v {
						n++
					}
				}
				count.SetText(fmt.Sprintf("%d chosen", n))
			}
			c.Refresh()
		})
	search := widget.NewEntry()
	search.SetPlaceHolder("Search: words of the name, folder or description")
	search.OnChanged = func(s string) {
		shown = filterPicks(all, s)
		list.Refresh()
	}
	content := container.NewBorder(search, count, nil, nil, list)
	d := dialog.NewCustomConfirm("Add queries", "Add", "Cancel", content, func(ok bool) {
		if !ok {
			return
		}
		var add []*report.Entry
		for _, n := range order {
			if chosen[n] {
				add = append(add, &report.Entry{Query: n.QueryID})
			}
		}
		if len(add) == 0 {
			return
		}
		if len(b.cur.Chapters) == 0 {
			b.cur.Chapters = []*report.Chapter{{Title: "Chapter 1"}}
		}
		ch, en := parseID(b.sel)
		if ch < 0 || ch >= len(b.cur.Chapters) {
			ch = len(b.cur.Chapters) - 1
		}
		c := b.cur.Chapters[ch]
		at := len(c.Queries)
		if en >= 0 && en < len(c.Queries) {
			at = en + 1
		}
		qs := append([]*report.Entry{}, c.Queries[:at]...)
		qs = append(qs, add...)
		c.Queries = append(qs, c.Queries[at:]...)
		b.saveNow()
		b.selectTree(entryID(ch, at+len(add)-1))
		b.status.SetText("Added " + countWord(len(add), "query", "queries") + " to " + c.Title)
	}, b.w)
	d.Resize(fyne.NewSize(760, 600))
	d.Show()
	b.w.Canvas().Focus(search)
}

// --- the property panel

func (b *reportBuilder) setProps(title string, o fyne.CanvasObject) {
	head := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	head.Truncation = fyne.TextTruncateEllipsis
	b.props.Objects = []fyne.CanvasObject{container.NewBorder(head, nil, nil, nil, container.NewVScroll(o))}
	b.props.Refresh()
}

// textField is an entry that writes into the report as it is typed.
func (b *reportBuilder) textField(value string, multi bool, ro bool, set func(string)) *textBox {
	e := newTextBox() // in a multi-line introduction too, Tab moves on to the next field
	if multi {
		e.SetMinRowsVisible(5)
	} else {
		e.MultiLine, e.Wrapping = false, fyne.TextWrapOff
	}
	e.SetText(value)
	e.OnChanged = func(s string) {
		set(s)
		b.dirty = true
		b.autosave()
	}
	if ro {
		e.Disable()
	}
	return e
}

func (b *reportBuilder) showProps() {
	b.commit = nil
	if b.cur == nil {
		b.setProps("", widget.NewLabel(""))
		return
	}
	ro := b.cur.Builtin
	sp := b.cur
	if b.sel == "" {
		title := b.textField(sp.Title, false, ro, func(s string) {
			if strings.TrimSpace(s) != "" {
				sp.Title = strings.TrimSpace(s)
				b.list.Refresh()
			}
		})
		sub := b.textField(sp.Subtitle, false, ro, func(s string) { sp.Subtitle = strings.TrimSpace(s) })
		sub.SetPlaceHolder("e.g. the customer or the server")
		intro := b.textField(sp.Intro, true, ro, func(s string) { sp.Intro = strings.TrimSpace(s) })
		intro.SetPlaceHolder("Shown under the title")
		form := widget.NewForm(widget.NewFormItem("Title", title), widget.NewFormItem("Subtitle", sub),
			widget.NewFormItem("Introduction", intro))
		b.setProps("Report", container.NewVBox(form, b.hint(
			"Select a chapter or a query on the left to change it. A report always shows every query; "+
				"the health summary on top counts the warnings.")))
		return
	}
	c := b.chapter(b.sel)
	e := b.entry(b.sel)
	if c == nil {
		b.setProps("", widget.NewLabel(""))
		return
	}
	if e == nil {
		title := b.textField(c.Title, false, ro, func(s string) {
			if strings.TrimSpace(s) != "" {
				c.Title = strings.TrimSpace(s)
				b.tree.RefreshItem(b.sel)
			}
		})
		intro := b.textField(c.Intro, true, ro, func(s string) { c.Intro = strings.TrimSpace(s) })
		intro.SetPlaceHolder("Shown under the chapter title")
		form := widget.NewForm(widget.NewFormItem("Title", title), widget.NewFormItem("Introduction", intro))
		b.setProps("Chapter", container.NewVBox(form,
			b.hint(countWord(len(c.Queries), "query", "queries")+". Add queries… adds to this chapter.")))
		return
	}
	b.entryProps(e, ro)
}

func (b *reportBuilder) hint(s string) fyne.CanvasObject {
	l := widget.NewLabel(s)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	return l
}

func (b *reportBuilder) entryProps(e *report.Entry, ro bool) {
	n, path := b.look()(e.Query)
	if n == nil {
		title := b.textField(e.Title, false, ro, func(s string) { e.Title = strings.TrimSpace(s); b.tree.RefreshItem(b.sel) })
		b.setProps("Query", container.NewVBox(
			b.hint("This query is no longer in the library: the report shows it as a failed check. Remove it, "+
				"or add the query again with Add queries…"),
			widget.NewForm(widget.NewFormItem("Title", title))))
		return
	}
	where := widget.NewLabel(path)
	where.Wrapping = fyne.TextWrapWord
	title := b.textField(e.Title, false, ro, func(s string) {
		e.Title = strings.TrimSpace(s)
		b.tree.RefreshItem(b.sel)
	})
	title.SetPlaceHolder(n.Name)

	show := widget.NewRadioGroup([]string{showTableChoice, showChartChoice, showBothChoice}, nil)
	show.Horizontal = true
	switch e.Show {
	case report.ShowTable:
		show.SetSelected(showTableChoice)
	case report.ShowChart:
		show.SetSelected(showChartChoice)
	default:
		show.SetSelected(showBothChoice)
	}
	showItem := widget.NewFormItem("Show", show)
	if n.Graph() == "" {
		show.SetSelected(showTableChoice)
		show.Disable()
		showItem.HintText = "This query has no chart: give it one in the query's edit dialog"
	} else if ro {
		show.Disable()
	}
	show.OnChanged = func(s string) { // set after the selection above, so showing changes nothing
		switch s {
		case showTableChoice:
			e.Show = report.ShowTable
		case showChartChoice:
			e.Show = report.ShowChart
		default:
			e.Show = "" // both when the query has a chart
		}
		b.dirty = true
		b.autosave()
		b.tree.RefreshItem(b.sel)
	}

	rows := widget.NewEntry()
	if e.Rows > 0 {
		rows.SetText(strconv.Itoa(e.Rows))
	}
	rows.SetPlaceHolder("all")
	rowsItem := widget.NewFormItem("Rows", rows)
	rowsItem.HintText = "The most rows shown; the status looks at all of them"
	rows.OnChanged = func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			e.Rows = 0
		} else if v, err := strconv.Atoi(s); err == nil && v > 0 {
			e.Rows = v
		} else {
			return // checked by commit
		}
		b.dirty = true
		b.autosave()
		b.tree.RefreshItem(b.sel)
	}
	if ro {
		rows.Disable()
	}

	// status: from the query, or an own rule for this report. The rule rows
	// start from the entry's own rule, or else from (a copy of) the query's, so
	// switching to an own rule only needs what differs.
	seed := e.Status
	if seed == nil {
		seed = copyRule(n.Status)
	}
	sf := b.u.newStatusFields(querylib.Node{Status: seed}, nil, nil)
	sf.message.SetMinRowsVisible(5) // as in the query's Report settings
	b.u.describeColumns(n.SQL, func(names []string, _ []resultset.Kind) { sf.setColumns(names) })
	var form *widget.Form
	from := widget.NewRadioGroup([]string{statusFromQuery + ": " + describeRule(n.Status), statusOwn}, nil)
	if e.Status != nil {
		from.SetSelected(statusOwn)
	} else {
		from.SetSelected(from.Options[0])
	}
	sf.disable(ro || e.Status == nil)
	from.OnChanged = func(s string) {
		sf.disable(ro || s != statusOwn)
		b.dirty = true
		if form != nil {
			form.Refresh() // the labels grey out with their fields
		}
	}
	if ro {
		from.Disable()
	}
	b.commit = func() error {
		if ro {
			return nil
		}
		if s := strings.TrimSpace(rows.Text); s != "" {
			if v, err := strconv.Atoi(s); err != nil || v <= 0 {
				return fmt.Errorf("rows: give a number above 0, or leave it empty for all rows")
			}
		}
		if from.Selected != statusOwn {
			if e.Status != nil {
				e.Status = nil
				b.dirty = true
				b.tree.RefreshItem(b.sel)
			}
			return nil
		}
		var with querylib.Node
		if err := sf.apply(&with); err != nil {
			return err
		}
		if with.Status == nil {
			with.Status = &status.Rule{} // "No status" in this report
		}
		if !sameRule(e.Status, with.Status) {
			e.Status = with.Status
			b.dirty = true
			b.tree.RefreshItem(b.sel)
		}
		return nil
	}

	open := widget.NewButtonWithIcon("Show in main window", theme.NavigateNextIcon(), func() { b.u.showQueryFromBuilder(n) })
	form = widget.NewForm(append([]*widget.FormItem{
		widget.NewFormItem("Query", where),
		widget.NewFormItem("Title", title),
		showItem,
		rowsItem,
		widget.NewFormItem("Status", from),
	}, sf.ruleItems()...)...)
	var notes []fyne.CanvasObject
	if len(params.Names(n.SQL)) > 0 {
		notes = append(notes, b.hint("⚠ This query needs a row of a master query ({name} parameters), so it cannot run in a report: "+
			"the report shows it as a failed check."))
	}
	if n.Description != "" {
		notes = append(notes, b.hint(n.Description))
	}
	box := container.NewVBox(form, container.NewHBox(open))
	box.Objects = append(box.Objects, notes...)
	b.setProps("Query", box)
}

// copyRule is a deep copy of a rule (nil for nil), so an own rule started
// from the query's never changes the query.
func copyRule(r *status.Rule) *status.Rule {
	if r == nil {
		return nil
	}
	data, _ := json.Marshal(r)
	var out status.Rule
	_ = json.Unmarshal(data, &out)
	return &out
}

// sameRule compares two rules by their JSON form.
func sameRule(a, c *status.Rule) bool {
	if a == nil || c == nil {
		return a == c
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(c)
	return string(x) == string(y)
}

// --- running

func (b *reportBuilder) run() {
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	if b.cur == nil {
		return
	}
	names, specs := b.u.reportChoices()
	for i, sp := range specs {
		if sp.Title == b.cur.Title && sp.Builtin == b.cur.Builtin && sp.QueryCount() == b.cur.QueryCount() {
			b.u.cfg.LastReport = names[i]
			break
		}
	}
	b.u.w.RequestFocus()
	b.u.showReportDialog()
}

// countWord: "1 query", "3 queries".
func countWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// showQueryFromBuilder shows (and runs) a query in the main window. Changing
// queries is done there, not in the builder.
func (u *appUI) showQueryFromBuilder(n *querylib.Node) {
	u.w.RequestFocus()
	if u.lib.Get(n.ID()) != n && !u.isBuiltin(n) {
		u.setStatus("This query is not in the tree")
		return
	}
	u.reveal(n)
	u.openQuery(n)
}
