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
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/config"
	"QNibbler/internal/connlist"
	"QNibbler/internal/datadir"
	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
	"QNibbler/internal/querylib"
)

// appUI is the main window and everything it shows.
type appUI struct {
	a fyne.App
	w fyne.Window

	cfg     config.Config
	cfgPath string
	data    datadir.Info // the shared data folder (queries.json, report-checks.json)
	lib     *querylib.Library

	sess      *pg.Session
	current   *querylib.Node // query opened from the tree
	master    *gridView      // the result of the query
	detail    *gridView      // the result of its detail query (clicked row)
	detailFor *querylib.Node // the query whose detail is shown, nil = none
	detailKey string         // the detail SQL last run (no rerun for the same row)
	dataBox   *fyne.Container

	lastSQL      string         // the last query that ran (auto-refresh repeats it)
	lastNode     *querylib.Node // its query in the tree, nil for ad-hoc SQL
	runGen       int            // counts runs; a refresh of an older run is dropped
	refreshEvery time.Duration  // 0 = auto-refresh off
	refreshStop  chan struct{}
	refreshing   bool
	explainShown bool // the grid shows an Explain plan: auto-refresh pauses
	refreshSel   *widget.Select

	picked                     *sessionPick // session of the clicked row (pid column)
	sessTools                  *fyne.Container
	cancelSessBtn, killSessBtn *widget.Button

	conns       *connlist.List // saved connections (connections.json)
	connProfile *connlist.Conn // the saved connection of the session, nil if none
	chosenConn  string         // name chosen in the Saved list of the connect form
	connStrip   *canvas.Rectangle
	baseTitle   string
	busy        bool
	stopReport  context.CancelFunc
	history     []historyItem
	suppress    bool // true while code (not the user) changes widgets

	// connection form (kept, so the form remembers what was typed)
	host, port, dbname, user, pass *widget.Entry
	ssl                            *widget.Select

	tree         *widget.Tree
	treeInfo     *widget.Label
	selected     *querylib.Node // last clicked in the tree (folder or query)
	suppressTree bool           // selecting from code: do not open or run
	badReload    time.Time      // a version of the query file that could not be read

	addQueryBtn, addFolderBtn, editNodeBtn, deleteNodeBtn, upBtn, downBtn *widget.Button

	editor     *sqlEntry
	queryTitle *widget.Label
	queryDesc  *widget.Label

	chart                             *chartView
	chartType, chartLabel, chartValue *widget.Select
	chartMsg                          *widget.Label

	historyList *widget.List

	tabs                                  *container.AppTabs
	tabSQL, tabData, tabChart, tabHistory *container.TabItem

	connLabel *widget.Label
	status    *widget.Label
	mascot    *mascot // the status bar Nibbler (busy indicator)
	readOnly  *widget.Check
	autoRun   *widget.Check
	goToData  *widget.Check

	connBtn, runBtn, explainBtn, stopBtn, reportBtn, advisorBtn *widget.Button
}

type historyItem struct {
	when    time.Time
	sql     string
	summary string
	ok      bool
}

func newUI(a fyne.App, w fyne.Window) *appUI { return &appUI{a: a, w: w} }

// build makes all widgets and returns the window content.
func (u *appUI) build() fyne.CanvasObject {
	u.loadSettings()
	u.initDataDir()
	u.loadConns()
	u.baseTitle = u.w.Title()

	// --- toolbar
	u.connBtn = widget.NewButtonWithIcon("Connect…", theme.LoginIcon(), u.toggleConnection)
	u.runBtn = widget.NewButtonWithIcon("Run", theme.MediaPlayIcon(), u.runEditor)
	u.runBtn.Importance = widget.HighImportance
	u.explainBtn = widget.NewButtonWithIcon("Explain", theme.InfoIcon(), u.explainEditor)
	u.stopBtn = widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), u.stop)
	u.reportBtn = widget.NewButtonWithIcon("Health report…", theme.DocumentIcon(), u.showReportDialog)
	u.advisorBtn = widget.NewButtonWithIcon("Advisor", theme.VisibilityIcon(), u.runAdvisor)
	u.autoRun = widget.NewCheck("Run on click", func(on bool) {
		if u.suppress {
			return
		}
		u.cfg.SetAutoRun(on)
		u.saveSettings()
	})
	u.goToData = widget.NewCheck("Go to data", func(on bool) {
		if u.suppress {
			return
		}
		u.cfg.GoToData = on
		u.saveSettings()
	})
	u.readOnly = widget.NewCheck("Read-only", u.onReadOnly)
	u.suppress = true
	u.autoRun.SetChecked(u.cfg.AutoRunEnabled())
	u.goToData.SetChecked(u.cfg.GoToData)
	u.readOnly.SetChecked(!u.cfg.AllowWrites)
	u.suppress = false
	u.refreshSel = u.newRefreshSelect()
	toolbar := container.NewHBox(u.connBtn, widget.NewSeparator(), u.runBtn, u.explainBtn, u.stopBtn, u.refreshSel,
		widget.NewSeparator(), u.advisorBtn, u.reportBtn, layout.NewSpacer(), u.autoRun, u.goToData, u.readOnly)

	// --- left: query tree
	u.treeInfo = widget.NewLabel("")
	u.treeInfo.Truncation = fyne.TextTruncateEllipsis
	u.tree = widget.NewTree(
		func(id widget.TreeNodeID) []widget.TreeNodeID { return u.lib.ChildIDs(id) },
		func(id widget.TreeNodeID) bool { return u.lib.IsBranch(id) },
		func(branch bool) fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			name := id
			if n := u.lib.Get(id); n != nil {
				name = n.Name
			}
			l.TextStyle = fyne.TextStyle{Bold: branch}
			l.SetText(name)
		},
	)
	u.tree.OnSelected = u.onTreeSelected
	left := container.NewBorder(nil, container.NewVBox(u.newTreeButtons(), u.treeInfo), nil, nil, u.tree)

	// --- tab: SQL
	u.queryTitle = widget.NewLabelWithStyle("Ad-hoc SQL", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	u.queryTitle.Truncation = fyne.TextTruncateEllipsis
	u.queryDesc = widget.NewLabel("Pick a query on the left, or type SQL here and press Run.")
	u.queryDesc.Wrapping = fyne.TextWrapWord
	u.editor = newSQLEntry(u.runEditor)
	u.editor.SetPlaceHolder("select …")
	hint := widget.NewLabelWithStyle(shortcutHint(), fyne.TextAlignLeading, fyne.TextStyle{Italic: true})
	newBtn := widget.NewButtonWithIcon("New", theme.ContentAddIcon(), func() {
		u.current = nil
		u.editor.SetText("")
		u.queryTitle.SetText("Ad-hoc SQL")
		u.queryDesc.SetText("Type SQL and press Run. A selection runs only the selected text.")
		u.tree.UnselectAll()
		u.w.Canvas().Focus(u.editor)
	})
	copySQL := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() {
		u.w.Clipboard().SetContent(u.editor.Text)
		u.setStatus("SQL copied to the clipboard")
	})
	formatBtn := widget.NewButtonWithIcon("Format", theme.MenuIcon(), u.formatEditor)
	saveLib := widget.NewButtonWithIcon("Save to library…", theme.DocumentSaveIcon(), u.saveEditorToLibrary)
	sqlTab := container.NewBorder(
		container.NewVBox(u.queryTitle, u.queryDesc),
		container.NewHBox(hint, layout.NewSpacer(), newBtn, formatBtn, copySQL, saveLib),
		nil, nil, u.editor)

	// --- tab: data grid
	u.master = newGridView(u, false, "No data yet: select a query and run it.", u.newSessionTools())
	u.master.onSorted = func() { u.drawChart() } // the chart follows the order of the grid
	u.master.onRow = func(i int) {
		u.pickSession(i)
		u.runDetail(i)
	}
	u.detail = newGridView(u, true, "")
	u.dataBox = container.NewStack(u.master.box)
	dataTab := u.dataBox

	// --- tab: chart
	u.chart = newChartView()
	u.chartType = widget.NewSelect([]string{"None", "Bar", "Line", "Pie"}, func(string) { u.onChartControls() })
	u.chartLabel = widget.NewSelect(nil, func(string) { u.onChartControls() })
	u.chartValue = widget.NewSelect(nil, func(string) { u.onChartControls() })
	u.suppress = true
	u.chartType.SetSelected("None")
	u.suppress = false
	u.chartMsg = widget.NewLabel("Run a query, then pick a chart type and the columns to use.")
	u.chartMsg.Wrapping = fyne.TextWrapWord
	controls := container.NewHBox(widget.NewLabel("Chart"), u.chartType,
		widget.NewLabel("Labels"), u.chartLabel, widget.NewLabel("Values"), u.chartValue)
	chartTab := container.NewBorder(container.NewVBox(controls, u.chartMsg), nil, nil, nil, container.NewVScroll(u.chart))

	// --- tab: history
	u.historyList = widget.NewList(
		func() int { return len(u.history) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			h := u.history[i]
			mark := "✓"
			if !h.ok {
				mark = "✗"
			}
			o.(*widget.Label).SetText(fmt.Sprintf("%s  %s  %s  —  %s", h.when.Format("15:04:05"), mark, h.summary, oneLine(h.sql)))
		},
	)
	u.historyList.OnSelected = func(i widget.ListItemID) {
		if i >= 0 && i < len(u.history) {
			u.current = nil
			u.editor.SetText(u.history[i].sql)
			u.queryTitle.SetText("From history (" + u.history[i].when.Format("15:04:05") + ")")
			u.queryDesc.SetText("Press Run to execute it again.")
			u.tabs.Select(u.tabSQL)
		}
		u.historyList.UnselectAll()
	}
	clearHist := widget.NewButton("Clear history", func() {
		u.history = nil
		u.historyList.Refresh()
	})
	historyTab := container.NewBorder(nil, container.NewHBox(layout.NewSpacer(), clearHist), nil, nil, u.historyList)

	u.tabSQL = container.NewTabItemWithIcon("SQL", theme.DocumentIcon(), sqlTab)
	u.tabData = container.NewTabItemWithIcon("Data", theme.GridIcon(), dataTab)
	u.tabChart = container.NewTabItemWithIcon("Chart", theme.ViewFullScreenIcon(), chartTab)
	u.tabHistory = container.NewTabItemWithIcon("History", theme.HistoryIcon(), historyTab)
	u.tabs = container.NewAppTabs(u.tabSQL, u.tabData, u.tabChart, u.tabHistory)

	split := container.NewHSplit(left, u.tabs)
	split.Offset = 0.27

	// --- status bar
	u.mascot = newMascot()
	u.status = widget.NewLabel("Ready")
	u.status.Truncation = fyne.TextTruncateEllipsis
	u.connLabel = widget.NewLabelWithStyle("Not connected", fyne.TextAlignTrailing, fyne.TextStyle{Bold: true})
	statusBar := container.NewBorder(nil, nil,
		container.NewCenter(u.mascot.img), u.connLabel, u.status)

	u.setLibrary(u.loadLibrary(u.queryFile(), false))
	u.refreshButtons()

	// Cmd/Ctrl+Enter and F5 also work when the editor has no focus
	run := func(fyne.Shortcut) { u.runEditor() }
	u.w.Canvas().AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyReturn, Modifier: fyne.KeyModifierShortcutDefault}, run)
	u.w.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyF5 {
			u.runEditor()
		}
	})

	return container.NewBorder(container.NewVBox(toolbar, u.newConnStrip(), widget.NewSeparator()),
		container.NewVBox(widget.NewSeparator(), statusBar), nil, nil, split)
}

// start runs after the window is shown: settings problems, then the login.
func (u *appUI) start() {
	if u.cfg.LegacyDevSettings {
		u.cfg.LegacyDevSettings = false
		u.saveSettings()
	}
	u.startupNotes(func() { u.showLogin(true) })
	go u.watchQueryFile()
}

// shutdown closes the session when the window closes.
func (u *appUI) shutdown() {
	if u.stopReport != nil {
		u.stopReport()
	}
	if u.sess != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = u.sess.Close(ctx)
	}
}

// --- settings

func (u *appUI) loadSettings() {
	path, err := config.Path()
	if err != nil {
		u.cfg = config.Default()
		return
	}
	u.cfgPath = path
	cfg, err := config.Load(path)
	u.cfg = cfg
	if err != nil {
		// shown once the window exists
		go func() {
			time.Sleep(500 * time.Millisecond)
			fyne.Do(func() {
				dialog.ShowError(fmt.Errorf("%v\nThe default settings are used; saving settings will replace the file", err), u.w)
			})
		}()
	}
}

func (u *appUI) saveSettings() {
	if u.cfgPath == "" {
		return
	}
	if err := config.Save(u.cfgPath, u.cfg); err != nil {
		u.setStatus("Could not save the settings: " + err.Error())
	}
}

// --- status and busy state

func (u *appUI) setStatus(s string) { u.status.SetText(oneLine(s)) }

func (u *appUI) setBusy(busy bool, what string) {
	u.busy = busy
	if busy {
		u.mascot.set(nibbler.Busy)
		u.setStatus(what)
	} else if u.mascot.mood == nibbler.Busy {
		u.mascot.set(nibbler.Idle)
	}
	u.refreshButtons()
}

func (u *appUI) connected() bool { return u.sess != nil && u.sess.Alive() }

func (u *appUI) refreshButtons() {
	enable := func(b *widget.Button, on bool) {
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	c := u.connected()
	enable(u.runBtn, c && !u.busy)
	enable(u.explainBtn, c && !u.busy)
	enable(u.reportBtn, c && !u.busy)
	enable(u.advisorBtn, c && !u.busy)
	enable(u.stopBtn, u.busy)
	enable(u.connBtn, !u.busy)
	if u.cancelSessBtn != nil {
		u.refreshSessionButtons()
	}
	if c {
		u.connBtn.SetText("Disconnect")
		u.connBtn.SetIcon(theme.LogoutIcon())
	} else {
		u.connBtn.SetText("Connect…")
		u.connBtn.SetIcon(theme.LoginIcon())
	}
}

// --- menu

func (u *appUI) menu() *fyne.MainMenu {
	runItem := fyne.NewMenuItem("Run", u.runEditor)
	exportItem := fyne.NewMenuItem("Export result", nil)
	exportItem.ChildMenu = u.master.exportMenu()
	runItem.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyReturn, Modifier: fyne.KeyModifierShortcutDefault}
	return fyne.NewMainMenu(
		fyne.NewMenu("File",
			fyne.NewMenuItem("Open query file…", u.openQueryFile),
			fyne.NewMenuItem("Reload query file", func() { u.setLibrary(u.loadLibrary(u.queryFile(), true)) }),
			fyne.NewMenuItem("Use the shared query library", func() { u.setQueryFile("") }),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Open data folder", func() { u.openFile(u.data.Dir) }),
			fyne.NewMenuItem("Edit report checks…", u.saveReportChecks),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Settings…", u.showSettings),
		),
		fyne.NewMenu("Database",
			fyne.NewMenuItem("Connect…", func() { u.showLogin(false) }),
			fyne.NewMenuItem("Disconnect", u.disconnect),
		),
		fyne.NewMenu("Query",
			runItem,
			fyne.NewMenuItem("Explain", u.explainEditor),
			fyne.NewMenuItem("Explain analyze… (runs the query)", u.explainAnalyzeEditor),
			fyne.NewMenuItem("Stop", u.stop),
			fyne.NewMenuItemSeparator(),
			exportItem,
		),
		fyne.NewMenu("Report",
			fyne.NewMenuItem("Advisor", u.runAdvisor),
			fyne.NewMenuItem("Health report…", u.showReportDialog),
		),
		fyne.NewMenu("Help",
			fyne.NewMenuItem("Keyboard and tips", u.showTips),
			fyne.NewMenuItem("About QNibbler", u.showAbout),
		),
	)
}

func orBuiltin(path, builtin string) string {
	if path == "" {
		return builtin
	}
	return path
}

func (u *appUI) showTips() {
	dialog.ShowInformation("Keyboard and tips", strings.Join([]string{
		shortcutHint() + ".",
		"With text selected in the editor, Run executes only the selection.",
		"Click a column header in the Data tab to sort; click again to reverse.",
		"Click a cell to see its full value at the bottom; the copy button copies it.",
		"Go to data (top right): a new query always opens on the Data tab; running the same",
		"query again keeps the tab you are on. Off: a query with a chart opens on the Chart tab.",
		"Advisor (toolbar): a quick check-up; it lists what it sees, with advice and a button",
		"that opens the query to look at. It uses the health report checks with a status rule.",
		"Explain shows the plan as steps with their share of the cost, plus findings; Query >",
		"Explain analyze runs the query and measures it. Text shows the plan as psql does.",
		"Right-click a cell: View record, Copy record as CSV, Show only rows with",
		"this value, and Cancel/Terminate on a row with a pid.",
		"Filter rows… (above the grid) keeps the rows containing the text; it only filters",
		"what is loaded, the query is not changed. Clear filter removes it.",
		"Export… (under the grid): copy as CSV or for a spreadsheet, save as CSV, JSON or Excel.",
		"Refresh (toolbar) runs the last query again every 5 to 60 seconds; Stop switches it off.",
		"A result with a pid column (e.g. Active queries): click a row, then Cancel query or",
		"Terminate session under the grid. Both always ask first.",
		"Connect… > Saved: pick a saved server, or Save as… with a name, colour and production",
		"flag (shared, no passwords). A production server is always read-only.",
		"A query with a detail query: click a row to run the detail for that row (grid below).",
		"Under the tree: add a query or folder, edit, delete, move up/down. A new item goes",
		"into the selected folder, or right after the selected query. Changes are saved",
		"to the query file at once; the first change of a session keeps a .bak copy.",
		"The query library is shared by every user of this computer (File > Open data folder).",
		"Save to library… (SQL tab) stores the editor's SQL and the chosen chart.",
		"Format (SQL tab and edit dialog) lays out the SQL: new lines and indents, keywords",
		"in capitals. Nothing else changes; it refuses if the query itself would change.",
		"Read-only (top right) makes the session refuse changes; statements that",
		"can change something always ask for confirmation first.",
		"Leave the password empty to use ~/.pgpass or PGPASSWORD.",
	}, "\n"), u.w)
}

func shortcutHint() string {
	mod := "Ctrl"
	if fyne.CurrentDevice().IsMobile() {
		return "Tap Run to execute"
	}
	if isMac() {
		mod = "⌘"
	}
	return mod + "+Enter or F5 runs the SQL"
}

// --- small helpers

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > 300 {
		s = string([]rune(s)[:299]) + "…"
	}
	return s
}

// themeColor gives a colour of the current theme.
func themeColor(name fyne.ThemeColorName) color.Color {
	s := fyne.CurrentApp().Settings()
	return s.Theme().Color(name, s.ThemeVariant())
}
