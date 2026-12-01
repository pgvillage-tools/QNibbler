package main

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/nibbler"
	"QNibbler/internal/plan"
	"QNibbler/internal/resultset"
	"QNibbler/internal/sqlguard"
)

// Visual Explain: Explain asks PostgreSQL for the plan as JSON (estimates,
// the query is not run); Explain analyze runs the query and measures it. The
// Data tab then shows the plan: findings on top, the steps as an indented
// table with each step's own share of the cost or time, and the full
// conditions of the selected step below. Text shows it as psql does.

// explainSQL wraps a statement in EXPLAIN (FORMAT JSON).
func explainSQL(sql string, analyze bool) string {
	opts := "FORMAT JSON, VERBOSE"
	if analyze {
		opts = "ANALYZE, BUFFERS, " + opts
	}
	return "EXPLAIN (" + opts + ") " + sqlguard.TrimTrailingSemicolons(sql)
}

// explainAnalyzeEditor runs the statement in the editor with EXPLAIN ANALYZE,
// after a confirmation: it really runs the query.
func (u *appUI) explainAnalyzeEditor() {
	sql := u.editor.SelectedText()
	if strings.TrimSpace(sql) == "" {
		sql = u.editor.Text
	}
	sql = strings.TrimSpace(sql)
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	if !sqlguard.IsSingleRead(sql) {
		dialog.ShowInformation("Explain analyze", "Explain analyze works on one statement that only reads (SELECT, WITH, VALUES, TABLE).\nSelect a single statement in the editor and try again.", u.w)
		return
	}
	d := dialog.NewConfirm("Explain analyze",
		"Explain analyze runs the query to measure it: it takes as long as the query itself,\n"+
			"and the server does the full work (the rows are not shown). A query that only reads\n"+
			"changes nothing. Stop cancels it.\n\nRun it?", func(ok bool) {
			if ok {
				u.execute(explainSQL(sql, true), nil, true)
			}
		}, u.w)
	d.SetConfirmText("Run and measure")
	d.SetDismissText("Cancel")
	d.Show()
}

// planFrom reads the JSON plan out of an EXPLAIN (FORMAT JSON) result.
func planFrom(res *resultset.Result) (*plan.Plan, error) {
	if res == nil || len(res.Rows) == 0 || len(res.Rows[0]) == 0 {
		return nil, fmt.Errorf("no plan returned")
	}
	var b strings.Builder
	for i := range res.Rows {
		b.WriteString(res.Cell(i, 0))
	}
	return plan.Parse(b.String())
}

// showPlan puts the plan view in the Data tab.
func (u *appUI) showPlan(p *plan.Plan) {
	u.dataBox.Objects = []fyne.CanvasObject{u.newPlanView(p, u.w, u.closePlan)}
	u.dataBox.Refresh()
	u.tabs.Select(u.tabData)
	u.mascot.set(nibbler.Hop)
	u.setStatus(p.Summary())
	u.refreshButtons()
}

// closePlan goes back to the result grid.
func (u *appUI) closePlan() {
	u.explainShown = false
	u.setupDetail(u.lastNode)
	u.setStatus("Plan closed")
}

// newPlanView builds the plan view; win owns its dialogs (the main window or a
// plan window of its own); back, when not nil, adds "Back to result".
func (u *appUI) newPlanView(p *plan.Plan, win fyne.Window, back func()) fyne.CanvasObject {
	rows := p.Rows()
	heaviest := 0
	for i, r := range rows {
		if r.Node.Share > rows[heaviest].Node.Share {
			heaviest = i
		}
	}

	// --- header
	kind := "Explain (estimated, not executed)"
	if p.Analyzed {
		kind = "Explain analyze (measured)"
	}
	title := widget.NewLabelWithStyle(kind, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	summary := widget.NewLabel(p.Summary())
	summary.Truncation = fyne.TextTruncateEllipsis

	// --- findings
	findings := container.NewVBox()
	fs := p.Findings()
	if len(fs) == 0 {
		findings.Add(container.NewHBox(widget.NewIcon(theme.ConfirmIcon()), widget.NewLabel("No obvious problems found in this plan.")))
	}
	for _, f := range fs {
		icon := theme.InfoIcon()
		if f.Warn {
			icon = theme.WarningIcon()
		}
		l := widget.NewLabel("I see: " + f.Text)
		l.Wrapping = fyne.TextWrapWord
		findings.Add(container.NewBorder(nil, nil, container.NewVBox(widget.NewIcon(icon)), nil,
			container.NewVBox(l, u.adviceBox(f.Advice, win))))
	}

	// --- the steps
	details := widget.NewLabel("Click a step to see its conditions.")
	details.Wrapping = fyne.TextWrapWord
	ownHead := "Own cost"
	if p.Analyzed {
		ownHead = "Own time"
	}
	heads := []string{"Step", "Share", "Rows", ownHead, "Details"}
	widths := []float32{400, 150, 260, 110, 600}
	barMax := float32(80)

	table := widget.NewTable(
		func() (int, int) { return len(rows), len(heads) },
		func() fyne.CanvasObject {
			bar := canvas.NewRectangle(color.Transparent)
			bar.SetMinSize(fyne.NewSize(0, 12))
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return container.NewBorder(nil, nil, container.NewCenter(bar), nil, l)
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			c := o.(*fyne.Container)
			l := c.Objects[0].(*widget.Label)
			bar := c.Objects[1].(*fyne.Container).Objects[0].(*canvas.Rectangle)
			n, depth := rows[id.Row].Node, rows[id.Row].Depth
			bar.SetMinSize(fyne.NewSize(0, 12))
			bar.FillColor = color.Transparent
			l.TextStyle = fyne.TextStyle{Bold: id.Row == heaviest && id.Col == 0}
			l.Importance = widget.MediumImportance
			switch id.Col {
			case 0:
				prefix := strings.Repeat("    ", depth)
				if depth > 0 {
					prefix += "└ "
				}
				l.SetText(prefix + n.Label())
			case 1:
				w := float32(math.Max(n.Share, 0)) * barMax
				if n.Share > 0 && w < 2 {
					w = 2
				}
				bar.SetMinSize(fyne.NewSize(w, 12))
				bar.FillColor = shareColor(n.Share, id.Row == heaviest)
				l.SetText(fmt.Sprintf("%.0f%%", n.Share*100))
			case 2:
				l.SetText(n.RowsText(p.Analyzed))
				if p.Analyzed && n.Misestimate() >= 10 {
					l.Importance = widget.WarningImportance
				}
			case 3:
				if p.Analyzed {
					l.SetText(fmt.Sprintf("%.2f ms", n.SelfTime))
				} else {
					l.SetText(fmt.Sprintf("%.1f", n.SelfCost))
				}
			case 4:
				l.SetText(strings.Join(n.Conditions, "  ·  "))
			}
			bar.Refresh()
			l.Refresh()
		})
	table.ShowHeaderRow = true
	table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		if id.Col >= 0 && id.Col < len(heads) {
			o.(*widget.Label).SetText(heads[id.Col])
		}
	}
	for i, w := range widths {
		table.SetColumnWidth(i, w)
	}
	table.OnSelected = func(id widget.TableCellID) {
		if id.Row < 0 || id.Row >= len(rows) {
			return
		}
		n := rows[id.Row].Node
		text := n.Label() + " — " + n.RowsText(p.Analyzed)
		for _, c := range n.Conditions {
			text += "\n" + c
		}
		details.SetText(text)
	}

	// --- text view (as psql shows it)
	text := widget.NewLabel(p.Text())
	text.TextStyle = fyne.TextStyle{Monospace: true}
	textView := container.NewScroll(text)
	textView.Hide()
	var textBtn *widget.Button
	textBtn = widget.NewButtonWithIcon("Text", theme.DocumentIcon(), func() {
		if textView.Visible() {
			textView.Hide()
			table.Show()
			textBtn.SetText("Text")
		} else {
			table.Hide()
			textView.Show()
			textBtn.SetText("Steps")
		}
	})
	copyBtn := widget.NewButtonWithIcon("Copy JSON", theme.ContentCopyIcon(), func() {
		win.Clipboard().SetContent(p.JSON)
		u.setStatus("Plan copied as JSON")
	})
	buttons := container.NewHBox(textBtn, copyBtn)
	if back != nil {
		buttons.Add(widget.NewButtonWithIcon("Back to result", theme.NavigateBackIcon(), back))
	}

	head := container.NewBorder(nil, nil, nil, buttons, container.NewVBox(title, summary))
	steps := container.NewBorder(nil, container.NewVBox(widget.NewSeparator(), details), nil, nil,
		container.NewStack(table, textView))
	// the advisor and the steps share the space; the divider can be moved
	split := container.NewVSplit(container.NewVScroll(findings), steps)
	split.Offset = 0.38
	if len(fs) <= 1 {
		split.Offset = 0.2
	}
	return container.NewBorder(container.NewVBox(head, widget.NewSeparator()), nil, nil, nil, split)
}

// adviceBox: the suggestion of a finding (SQL to copy, with a caution) and
// buttons for the read-only queries that help to look into it.
func (u *appUI) adviceBox(a plan.Advice, win fyne.Window) fyne.CanvasObject {
	box := container.NewVBox()
	if a.Suggest != "" {
		sql := widget.NewLabel("→ " + a.Suggest)
		sql.TextStyle = fyne.TextStyle{Monospace: true}
		sql.Wrapping = fyne.TextWrapWord
		suggest := a.Suggest
		copyBtn := widget.NewButtonWithIcon("Copy", theme.ContentCopyIcon(), func() {
			win.Clipboard().SetContent(suggest)
			u.setStatus("Copied: " + suggest + "  (QNibbler does not run it: paste it where you change things)")
		})
		copyBtn.Importance = widget.LowImportance
		box.Add(container.NewBorder(nil, nil, nil, copyBtn, sql))
		if a.SuggestNote != "" {
			note := widget.NewLabel(a.SuggestNote)
			note.Wrapping = fyne.TextWrapWord
			note.TextStyle = fyne.TextStyle{Italic: true}
			box.Add(note)
		}
	}
	if len(a.Looks) > 0 {
		row := container.NewHBox()
		for _, l := range a.Looks {
			l := l
			b := widget.NewButtonWithIcon(l.Label, theme.SearchIcon(), func() { u.runLook(l, win) })
			b.Importance = widget.LowImportance
			row.Add(b)
		}
		box.Add(row)
	}
	return box
}

// runLook runs a follow-up query of the plan advisor and shows its result in
// a window on top, so the plan stays where it is.
func (u *appUI) runLook(l plan.Look, win fyne.Window) {
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	sess := u.sess
	u.setBusy(true, "Looking: "+l.Title+"…")
	go func() {
		res, err := sess.Run(context.Background(), l.SQL, 500)
		fyne.Do(func() {
			u.setBusy(false, "")
			if err != nil {
				u.mascot.set(nibbler.Shock)
				dialog.ShowError(err, win)
				return
			}
			u.mascot.set(nibbler.Hop)
			g := newGridView(u, false, "")
			g.setResult(l.SQL, res)
			var d dialog.Dialog
			closeBtn := widget.NewButton("Close", func() { d.Hide() })
			closeBtn.Importance = widget.HighImportance
			content := container.NewBorder(nil, container.NewHBox(layout.NewSpacer(), closeBtn), nil, nil, g.box)
			d = dialog.NewCustomWithoutButtons(l.Title, content, win)
			d.Resize(fyne.NewSize(900, 420))
			d.Show()
			u.setStatus(l.Title + ": " + res.Summary())
		})
	}()
}

// shareColor: red for the heaviest step, orange from 20%, else the theme's primary colour.
func shareColor(share float64, heaviest bool) color.Color {
	switch {
	case heaviest && share >= 0.2:
		return themeColor(theme.ColorNameError)
	case share >= 0.2:
		return themeColor(theme.ColorNameWarning)
	}
	return themeColor(theme.ColorNamePrimary)
}
