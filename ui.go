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
	"QNibbler/internal/status"
)

// appUI is the main window and everything it shows.
type appUI struct {
	a fyne.App
	w fyne.Window

	cfg     config.Config
	cfgPath string
	data    datadir.Info // the shared data folder (queries.json, reports.json)
	lib     *querylib.Library
	builtin *querylib.Library // the starter library of this version: the read-only Built-in branch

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

	picked *sessionPick // session of the clicked row (pid column)

	conns       *connlist.List // saved connections (connections.json)
	connProfile *connlist.Conn // the saved connection of the session, nil if none
	chosenConn  string         // name chosen in the Saved list of the connect form
	connStrip   *canvas.Rectangle
	baseTitle   string
	busy        bool
	stopReport  context.CancelFunc
	pulse       *pulseWindow   // the Server pulse window, nil when closed
	builder     *reportBuilder // the Report builder window, nil when closed
	locks       *lockWindow    // the Lock tree window, nil when closed
	storage     *storageWindow // the Storage treemap window, nil when closed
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
	chartCol                          *widget.Select // heatmap: the column of the heatmap columns
	chartLabelTxt, chartColTxt        *widget.Label  // "Labels"/"Rows", "Columns"
	chartColor                        *widget.Select // bar, line, heatmap: the palette colour
	chartColorTxt                     *widget.Label
	chartSwatch                       *canvas.Rectangle
	chartBase                         string // the chart message, back after hovering a heatmap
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

	connBtn, runBtn, explainBtn, stopBtn, reportBtn, advisorBtn, pulseBtn, locksBtn, storageBtn *widget.Button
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
	u.builtin = querylib.Starter()
	u.baseTitle = u.w.Title()

	// --- toolbar
	u.connBtn = widget.NewButtonWithIcon("Connect…", theme.LoginIcon(), u.toggleConnection)
	u.runBtn = widget.NewButtonWithIcon("Run", theme.MediaPlayIcon(), u.runEditor)
	u.runBtn.Importance = widget.HighImportance
	u.explainBtn = widget.NewButtonWithIcon("Explain", theme.InfoIcon(), u.explainEditor)
	u.stopBtn = widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), u.stop)
	u.reportBtn = widget.NewButtonWithIcon("Health report…", theme.DocumentIcon(), u.showReportDialog)
	u.advisorBtn = widget.NewButtonWithIcon("Advisor", theme.VisibilityIcon(), u.runAdvisor)
	u.pulseBtn = widget.NewButtonWithIcon("Pulse", theme.MediaRecordIcon(), u.openPulse)
	u.locksBtn = widget.NewButtonWithIcon("Locks", theme.ListIcon(), u.openLockTree)
	u.storageBtn = widget.NewButtonWithIcon("Storage", theme.StorageIcon(), u.openStorage)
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
		widget.NewSeparator(), u.pulseBtn, u.locksBtn, u.storageBtn, u.advisorBtn, u.reportBtn, layout.NewSpacer(), u.autoRun, u.goToData, u.readOnly)

	// --- left: query tree
	u.treeInfo = widget.NewLabel("")
	u.treeInfo.Truncation = fyne.TextTruncateEllipsis
	u.tree = widget.NewTree(
		func(id widget.TreeNodeID) []widget.TreeNodeID { return u.treeChildIDs(id) },
		func(id widget.TreeNodeID) bool { return u.treeIsBranch(id) },
		func(branch bool) fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			u.updateTreeItem(id, branch, o.(*widget.Label))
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
	u.master = newGridView(u, false, "No data yet: select a query and run it.")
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
	u.chartType = widget.NewSelect([]string{"None", "Bar", "Line", "Pie", "Heatmap"}, func(string) { u.onChartControls() })
	u.chartCol = widget.NewSelect(nil, func(string) { u.onChartControls() })
	u.chartLabelTxt = widget.NewLabel("Labels")
	u.chartColTxt = widget.NewLabel("Columns")
	u.chartColor = widget.NewSelect(colorChoices(), func(string) { u.onChartControls() })
	u.chartColorTxt = widget.NewLabel("Colour")
	u.chartSwatch = newSwatch()
	u.suppress = true
	u.chartColor.SetSelected(colorChoices()[0])
	u.suppress = false
	u.chart.onHover = func(info string) {
		if info == "" {
			u.chartMsg.SetText(u.chartBase)
		} else {
			u.chartMsg.SetText(info)
		}
	}
	u.chartLabel = widget.NewSelect(nil, func(string) { u.onChartControls() })
	u.chartValue = widget.NewSelect(nil, func(string) { u.onChartControls() })
	u.suppress = true
	u.chartType.SetSelected("None")
	u.suppress = false
	u.chartMsg = widget.NewLabel("Run a query, then pick a chart type and the columns to use.")
	u.chartBase = u.chartMsg.Text
	u.chartMsg.Wrapping = fyne.TextWrapWord
	controls := container.NewHBox(widget.NewLabel("Chart"), u.chartType,
		u.chartLabelTxt, u.chartLabel, u.chartColTxt, u.chartCol, widget.NewLabel("Values"), u.chartValue,
		u.chartColorTxt, container.NewCenter(u.chartSwatch), u.chartColor)
	u.showChartCols("")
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
	u.closePulse()
	u.closeLockTree()
	u.closeStorage()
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
		u.cfg = config.Defaults()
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

func (u *appUI) setStatus(s string) {
	if u.status.Importance != widget.MediumImportance {
		u.status.Importance = widget.MediumImportance
		u.status.Refresh()
	}
	u.status.SetText(oneLine(s))
}

// setStatusLevel shows a status line in the colour of a query's traffic light.
func (u *appUI) setStatusLevel(s string, st status.Status) {
	u.setStatus(s)
	switch st {
	case status.Crit:
		u.status.Importance = widget.DangerImportance
	case status.Warn:
		u.status.Importance = widget.WarningImportance
	case status.OK:
		u.status.Importance = widget.SuccessImportance
	}
	u.status.Refresh()
}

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
	enable(u.pulseBtn, c)
	enable(u.locksBtn, c)
	enable(u.storageBtn, c)
	enable(u.stopBtn, u.busy)
	enable(u.connBtn, !u.busy)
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
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Settings…", u.showSettings),
		),
		fyne.NewMenu("Database",
			fyne.NewMenuItem("Connect…", func() { u.showLogin(false) }),
			fyne.NewMenuItem("Disconnect", u.disconnect),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Server pulse", u.openPulse),
			fyne.NewMenuItem("Lock tree", u.openLockTree),
			fyne.NewMenuItem("Storage treemap", u.openStorage),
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
			fyne.NewMenuItem("Report builder…", u.openReportBuilder),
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
		"Pulse (toolbar): a separate window with nine live tiles (connections, transactions,",
		"cache hit, locks, longest query, replication, rows, WAL, temp files) over 5–30 minutes.",
		"Locks (toolbar, or the Waiting locks tile): who blocks whom as a tree, root causes on",
		"top in red; right-click a session for Explain, Cancel or Terminate. As a table opens",
		"Blocked sessions in the main window.",
		"Storage (toolbar): the tables as blocks sized by disk space, per schema, coloured by",
		"dead rows; click a schema to zoom in, right-click a table for its indexes.",
		"Advisor (toolbar): a quick check-up; it lists what it sees, with advice and a button",
		"that opens the query to look at. It runs every query with a status rule (yours and built-in).",
		"Report builder (Report menu): make your own reports from the query library: chapters of",
		"queries, each shown as table, chart or both. Health report… runs one and writes it as HTML.",
		"Status (edit dialog): a query can warn when a value is above, below or equal to something,",
		"or when there are rows; after running it the status bar shows its traffic light.",
		"Heatmap (Chart tab): pick the columns for the rows, the columns and the value, e.g. day,",
		"hour and count; point at a cell for its value. Empty cells have no value in the result.",
		"Colour (Chart tab, for bar, line and heatmap): pick a palette colour; Save to library",
		"stores it with the query.",
		"Explain shows the plan as steps with their share of the cost, plus findings; Query >",
		"Explain analyze runs the query and measures it. Text shows the plan as psql does.",
		"Right-click a cell: View record, Copy record as CSV, Show only rows with",
		"this value, and Cancel/Terminate on a row with a pid.",
		"Filter rows… (above the grid) keeps the rows containing the text; it only filters",
		"what is loaded, the query is not changed. Clear filter removes it.",
		"Export… (under the grid): copy as CSV or for a spreadsheet, save as CSV, JSON or Excel.",
		"Refresh (toolbar) runs the last query again every 5 to 60 seconds; Stop switches it off.",
		"A result with a pid column (e.g. Active queries): right-click a row for Explain query,",
		"Cancel query or Terminate session. Cancel and Terminate always ask first.",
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
