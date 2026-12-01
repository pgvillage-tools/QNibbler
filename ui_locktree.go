package main

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/locktree"
	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
)

// Lock tree: a separate window that shows who blocks whom as a tree, the root
// causes on top. It refreshes every few seconds on its own read-only
// connection (like the Server pulse); a right-click on a session offers
// Explain query, Cancel query and Terminate session. "As a table" opens the
// Blocked sessions query in the main window.

type lockWindow struct {
	u        *appUI
	w        fyne.Window
	sess     *pg.Session
	data     *locktree.Tree
	roots    string // the root pids of the last refresh, to open new chains
	tree     *widget.Tree
	summary  *widget.Label
	detail   *fyne.Container // the grid of the selected session
	status   *widget.Label
	selected string
	mascot   *mascot
	paused   atomic.Bool
	interval atomic.Int64
	stop     chan struct{}
	wake     chan struct{}
}

// openLockTree opens the Lock tree window (or brings it to the front).
func (u *appUI) openLockTree() {
	if u.locks != nil {
		u.locks.w.RequestFocus()
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	params := u.sess.Params()
	params.ReadOnly = true
	lw := &lockWindow{u: u, data: &locktree.Tree{}, stop: make(chan struct{}), wake: make(chan struct{}, 1)}
	lw.interval.Store(int64(5 * time.Second))
	name := params.Label()
	if u.connProfile != nil {
		name = u.connProfile.Name
	}
	lw.w = u.a.NewWindow("Lock tree – " + name)
	lw.w.SetIcon(appIcon)
	lw.w.SetContent(lw.build())
	lw.w.Resize(fyne.NewSize(1000, 640))
	lw.w.SetOnClosed(lw.close)
	u.locks = lw
	lw.w.Show()
	lw.status.SetText("Connecting a separate read-only connection…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sess, err := pg.Connect(ctx, params)
		fyne.Do(func() {
			if err != nil {
				lw.status.SetText("Could not connect: " + err.Error())
				return
			}
			select {
			case <-lw.stop:
				go sess.Close(context.Background())
				return
			default:
			}
			lw.sess = sess
			go lw.loop()
		})
	}()
}

// closeLockTree closes the Lock tree window (disconnect, other server).
func (u *appUI) closeLockTree() {
	if u.locks != nil {
		u.locks.w.Close()
	}
}

func (lw *lockWindow) build() fyne.CanvasObject {
	interval := widget.NewSelect([]string{"2 s", "5 s", "10 s"}, func(s string) {
		lw.interval.Store(int64(parseChoice(s, time.Second)))
		lw.poke()
	})
	interval.SetSelected("5 s")
	var pause *widget.Button
	pause = widget.NewButtonWithIcon("Pause", theme.MediaPauseIcon(), func() {
		if lw.paused.Load() {
			lw.paused.Store(false)
			pause.SetText("Pause")
			pause.SetIcon(theme.MediaPauseIcon())
			lw.poke()
		} else {
			lw.paused.Store(true)
			pause.SetText("Resume")
			pause.SetIcon(theme.MediaPlayIcon())
			lw.status.SetText("Paused: the tree stays as it is")
		}
	})
	asTable := widget.NewButtonWithIcon("As a table", theme.GridIcon(), func() {
		lw.u.lookAtPath("Activity / Blocked sessions")
	})
	top := container.NewHBox(widget.NewLabel("Every"), interval, layout.NewSpacer(), asTable, pause)

	lw.summary = widget.NewLabelWithStyle("Looking…", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	lw.tree = widget.NewTree(lw.childIDs, lw.isBranch,
		func(bool) fyne.CanvasObject { return newLockItem(lw) },
		func(id widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			it := o.(*lockItem)
			it.id = id
			root := !strings.Contains(id, "/")
			it.TextStyle = fyne.TextStyle{Bold: root}
			it.Importance = widget.MediumImportance
			if root {
				it.Importance = widget.DangerImportance
			}
			it.SetText(lw.data.Label(lastPid(id), root))
		})
	lw.tree.OnSelected = func(id widget.TreeNodeID) {
		lw.selected = id
		lw.showDetail(lastPid(id))
	}
	lw.detail = container.NewVBox()
	lw.showNote("Click a session to see its details; right-click for Explain, Cancel or Terminate.")
	lw.status = widget.NewLabel("")
	lw.status.Truncation = fyne.TextTruncateEllipsis
	lw.mascot = newMascot()

	split := container.NewVSplit(lw.tree, container.NewVScroll(lw.detail))
	split.Offset = 0.5 // the detail grid needs room for the query too
	bottom := container.NewBorder(nil, nil, container.NewCenter(lw.mascot.img), nil, lw.status)
	return container.NewBorder(container.NewVBox(top, lw.summary, widget.NewSeparator()), bottom, nil, nil, split)
}

// Tree IDs are paths of pids: "205", "205/209", "205/213/217".
func lastPid(id string) int {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		id = id[i+1:]
	}
	n, _ := strconv.Atoi(id)
	return n
}

func (lw *lockWindow) childIDs(id widget.TreeNodeID) []widget.TreeNodeID {
	if id == "" {
		out := make([]string, len(lw.data.Roots))
		for i, r := range lw.data.Roots {
			out[i] = strconv.Itoa(r)
		}
		return out
	}
	onPath := map[string]bool{}
	for _, p := range strings.Split(id, "/") {
		onPath[p] = true
	}
	var out []string
	for _, c := range lw.data.Children[lastPid(id)] {
		if s := strconv.Itoa(c); !onPath[s] { // a deadlock cycle is shown once
			out = append(out, id+"/"+s)
		}
	}
	return out
}

func (lw *lockWindow) isBranch(id widget.TreeNodeID) bool {
	return id == "" || len(lw.childIDs(id)) > 0
}

func (lw *lockWindow) poke() {
	select {
	case lw.wake <- struct{}{}:
	default:
	}
}

func (lw *lockWindow) loop() {
	for {
		if !lw.paused.Load() {
			lw.refresh()
		}
		select {
		case <-lw.stop:
			return
		case <-lw.wake:
		case <-time.After(time.Duration(lw.interval.Load())):
		}
	}
}

func (lw *lockWindow) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := lw.sess.Run(ctx, locktree.SQL, 2000)
	at := time.Now()
	fyne.Do(func() {
		select {
		case <-lw.stop:
			return
		default:
		}
		if err != nil {
			lw.status.SetText("Refresh failed: " + err.Error())
			if !lw.sess.Alive() {
				lw.status.SetText("The lock tree connection was lost: close this window and open it again")
				lw.paused.Store(true)
			}
			return
		}
		t, perr := locktree.Parse(res)
		if perr != nil {
			lw.status.SetText(perr.Error())
			return
		}
		if lw.paused.Load() {
			return
		}
		lw.data = t
		roots := make([]string, len(t.Roots))
		for i, r := range t.Roots {
			roots[i] = strconv.Itoa(r)
		}
		key := strings.Join(roots, ",")
		lw.tree.Refresh()
		if key != lw.roots {
			lw.tree.OpenAllBranches() // a new chain: show it whole
			if key != "" {
				lw.mascot.set(nibbler.Shock)
			} else {
				lw.mascot.set(nibbler.Hop)
			}
			lw.roots = key
		}
		lw.summary.SetText(t.Summary())
		if lw.selected != "" {
			if _, still := t.Sessions[lastPid(lw.selected)]; still {
				lw.showDetail(lastPid(lw.selected))
			} else {
				lw.selected = ""
				lw.showNote("The selected session no longer waits or blocks.")
			}
		}
		lw.status.SetText("Updated " + at.Format("15:04:05") + " · its own read-only connection · right-click a session for Explain, Cancel or Terminate")
	})
}

// showDetail fills the grid under the tree with the fields of a session, laid
// out like View record: the names bold on the left, the values on the right.
func (lw *lockWindow) showDetail(pid int) {
	form := container.New(layout.NewFormLayout())
	for _, f := range lw.data.Fields(pid) {
		name := widget.NewLabelWithStyle(f.Name, fyne.TextAlignTrailing, fyne.TextStyle{Bold: true})
		val := widget.NewLabel(f.Value)
		val.Wrapping = fyne.TextWrapWord
		switch f.Name {
		case "Query", "Last query":
			val.TextStyle = fyne.TextStyle{Monospace: true}
		case "Waits for", "Blocks", "Deadlock":
			val.Importance = widget.DangerImportance
		}
		form.Add(name)
		form.Add(val)
	}
	lw.detail.Objects = []fyne.CanvasObject{container.NewThemeOverride(form, newCompactTheme())}
	lw.detail.Refresh()
}

// compactTheme is the app's theme with less space around labels, for the
// detail grid: the same text, about half the space between the rows.
type compactTheme struct{ fyne.Theme }

func newCompactTheme() fyne.Theme { return compactTheme{theme.Current()} }

func (t compactTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameInnerPadding: // the space inside a label; the gaps between the columns stay
		return t.Theme.Size(n) / 3
	}
	return t.Theme.Size(n)
}

// showNote puts a short note in place of the grid.
func (lw *lockWindow) showNote(text string) {
	note := widget.NewLabel(text)
	note.Wrapping = fyne.TextWrapWord
	note.Importance = widget.LowImportance
	lw.detail.Objects = []fyne.CanvasObject{note}
	lw.detail.Refresh()
}

// pick turns a session of the tree into the form Cancel and Terminate use.
func (lw *lockWindow) pick(pid int) *sessionPick {
	s := lw.data.Sessions[pid]
	if s == nil {
		return nil
	}
	since := locktree.Duration(s.QuerySecs)
	if strings.HasPrefix(s.State, "idle in transaction") {
		since = locktree.Duration(s.StateSecs)
	}
	return &sessionPick{pid: s.Pid, user: s.User, db: s.DB, state: s.State, query: s.Query,
		application: s.App, runningSince: since}
}

func (lw *lockWindow) showMenu(id string, at fyne.Position) {
	pid := lastPid(id)
	if lw.data.Sessions[pid] == nil {
		return
	}
	p := strconv.Itoa(pid)
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Explain query (pid "+p+")…", func() { lw.u.explainSession(pid) }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Cancel query (pid "+p+")…", func() { lw.u.signalPick(lw.pick(pid), false, lw.w, lw.poke) }),
		fyne.NewMenuItem("Terminate session (pid "+p+")…", func() { lw.u.signalPick(lw.pick(pid), true, lw.w, lw.poke) }),
	)
	widget.NewPopUpMenu(menu, lw.w.Canvas()).ShowAtPosition(at)
}

func (lw *lockWindow) close() {
	select {
	case <-lw.stop:
		return
	default:
	}
	close(lw.stop)
	if lw.sess != nil {
		go lw.sess.Close(context.Background())
	}
	lw.mascot.stopAnim()
	lw.u.locks = nil
}

// lockItem is a row of the tree: a left click selects it, a right click
// opens the session menu.
type lockItem struct {
	widget.Label
	lw *lockWindow
	id string
}

func newLockItem(lw *lockWindow) *lockItem {
	it := &lockItem{lw: lw}
	it.Truncation = fyne.TextTruncateEllipsis
	it.ExtendBaseWidget(it)
	return it
}

func (it *lockItem) Tapped(*fyne.PointEvent) {
	if it.id != "" {
		it.lw.tree.Select(it.id)
	}
}

func (it *lockItem) TappedSecondary(e *fyne.PointEvent) {
	if it.id != "" {
		it.lw.tree.Select(it.id)
		it.lw.showMenu(it.id, e.AbsolutePosition)
	}
}
