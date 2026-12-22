package main

import (
	"context"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"QNibbler/internal/eggs"
	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
	"QNibbler/internal/sqlfmt"
	"QNibbler/internal/sqlguard"
	"QNibbler/internal/status"
)

// runEditor runs the selected text, or the whole editor.
func (u *appUI) runEditor() {
	sql := u.editor.SelectedText()
	node := (*querylib.Node)(nil)
	if strings.TrimSpace(sql) == "" {
		sql = u.editor.Text
		// still the query from the tree? Then its chart settings apply.
		if u.current != nil && sqlfmt.Same(sql, u.current.SQL) {
			node = u.current
		}
	}
	u.runSQL(sql, node, false)
}

// explainEditor shows the plan of the statement in the editor.
func (u *appUI) explainEditor() {
	sql := u.editor.SelectedText()
	if strings.TrimSpace(sql) == "" {
		sql = u.editor.Text
	}
	u.runSQL(sql, nil, true)
}

func (u *appUI) runSQL(sql string, node *querylib.Node, explain bool) {
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	if !explain && eggs.IsCoffee(sql) {
		u.serveCoffee(sql)
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	sql = strings.TrimSpace(sql)
	kind := sqlguard.Classify(sql)
	if kind == sqlguard.Empty {
		u.setStatus("Nothing to run")
		return
	}
	if u.askParams(sql, node, explain) { // {name} and optional parts [[ … ]]: ui_optsql.go
		return
	}
	if explain {
		if !sqlguard.IsSingleRead(sql) {
			dialog.ShowInformation("Explain", "Explain works on one statement that only reads (SELECT, WITH, VALUES, TABLE).\nSelect a single statement in the editor and try again.", u.w)
			return
		}
		u.execute(explainSQL(sql, false), nil, true)
		return
	}
	if kind == sqlguard.Write {
		msg := "This SQL can change data, settings or sessions:\n\n" + preview(sql, 600) + "\n\nRun it?"
		if u.sess.ReadOnly() {
			msg += "\n\nThe session is read-only: PostgreSQL refuses changes to data, but\nfunctions such as pg_terminate_backend() still take effect."
		}
		dialog.ShowConfirm("Run a statement that can change things?", msg, func(ok bool) {
			if ok {
				u.execute(sql, node, false)
			}
		}, u.w)
		return
	}
	u.execute(sql, node, false)
}

// serveCoffee answers "select * from pg_stat_coffee" without the server.
func (u *appUI) serveCoffee(sql string) {
	u.runGen++ // auto-refresh must not replace the coffee with the previous query
	u.lastSQL, u.lastNode, u.explainShown = "", nil, false
	res := eggs.Coffee(time.Now(), len(u.history))
	u.addHistory(sql, res, nil)
	u.showResult(strings.TrimSpace(sql), res, &querylib.Node{Name: "pg_stat_coffee", GraphType: "pie", LabCol: 0, ValCol: 1})
	u.master.setMessage(eggs.CoffeeNote, false)
	u.chartMsg.SetText(eggs.CoffeeNote)
	u.setStatus("Coffee served: " + res.Summary())
}

// execute runs SQL in the background and shows the result. An Explain is a
// one-off look: it does not become the query that auto-refresh repeats, and
// auto-refresh pauses while its plan is shown.
func (u *appUI) execute(sql string, node *querylib.Node, explain bool) {
	sess, maxRows := u.sess, u.cfg.MaxRows
	u.runGen++
	gen := u.runGen
	u.setBusy(true, "Running… (Stop cancels it on the server)")
	go func() {
		res, err := sess.Run(context.Background(), sql, maxRows)
		fyne.Do(func() {
			u.setBusy(false, "")
			u.addHistory(sql, res, err)
			if err != nil {
				u.showQueryError(err)
				if !sess.Alive() {
					u.autoRefreshOff("")
					u.connectionLost()
				}
				return
			}
			if gen == u.runGen {
				u.explainShown = explain
				if !explain {
					u.lastSQL, u.lastNode = sql, node
				}
			}
			if explain {
				// a JSON plan: the plan view; anything else: the grid as before
				if p, perr := planFrom(res); perr == nil {
					u.showPlan(p)
					return
				}
			}
			u.showResult(sql, res, node)
		})
	}()
}

// stop cancels the running statement (and a running report).
func (u *appUI) stop() {
	if u.busy {
		u.mascot.set(nibbler.Jump)
	}
	u.autoRefreshOff("Auto-refresh off (Stop)")
	if u.stopReport != nil {
		u.stopReport()
	}
	if u.sess == nil {
		return
	}
	sess := u.sess
	u.setStatus("Cancelling…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := sess.Cancel(ctx); err != nil {
			fyne.Do(func() { u.setStatus("Cancel failed: " + err.Error()) })
		}
	}()
}

func (u *appUI) showQueryError(err error) {
	if pg.Code(err) != "57014" { // not when the user cancelled it (Stop)
		u.mascot.set(nibbler.Shock)
	}
	u.setStatus("Failed: " + err.Error())
	u.master.setMessage(err.Error(), true)
	u.tabs.Select(u.tabData)
}

func (u *appUI) showResult(sql string, res *resultset.Result, node *querylib.Node) {
	// the same query again (Run, or clicking it once more)?
	again := u.master.res.HasColumns() && sqlfmt.Same(sql, u.master.sql)
	u.master.setResult(sql, res)
	u.mascot.set(nibbler.Hop)
	u.setupDetail(node)
	u.updateSessionTools(false)
	u.setStatus(res.Summary())
	if line, st, ok := statusLine(node, sql, res); ok {
		u.setStatusLevel(line+" · "+res.Summary(), st)
		if st == status.Crit {
			u.mascot.set(nibbler.Shock)
		}
	}
	u.refreshButtons()

	chart := u.updateChartControls(node)
	switch {
	case u.goToData.Checked && again:
		// keep the tab the user is on
	case u.goToData.Checked:
		u.tabs.Select(u.tabData)
	case chart:
		u.tabs.Select(u.tabChart)
	default:
		u.tabs.Select(u.tabData)
	}
}

// statusLine is the traffic light of a query with a status rule, for the
// status bar: "⚠ Warning: shop: cache_hit_pct = 85.10 (below 99)". Only when
// the SQL that ran is the query's own (an edited SQL may not fit the rule).
func statusLine(node *querylib.Node, sql string, res *resultset.Result) (string, status.Status, bool) {
	if node == nil || node.Status.IsEmpty() || res == nil || !res.HasColumns() || !sqlfmt.Same(sql, node.SQL) {
		return "", status.Info, false
	}
	st, why := status.Evaluate(node.Status, res)
	var line string
	switch st {
	case status.OK:
		line = "✓ OK"
	case status.Warn:
		line = "⚠ Warning: " + why
	case status.Crit:
		line = "✖ Critical: " + why
	case status.Error:
		line = "Status rule: " + why
	default:
		return "", st, false
	}
	if (st == status.Warn || st == status.Crit) && node.Status.Message != "" {
		line += " — " + firstLine(node.Status.Message) // the whole advice is in the report and the Advisor
	}
	return line, st, true
}

// --- history

func (u *appUI) addHistory(sql string, res *resultset.Result, err error) {
	h := historyItem{when: time.Now(), sql: sql, ok: err == nil}
	if err != nil {
		h.summary = "failed: " + oneLine(err.Error())
	} else {
		h.summary = res.Summary()
	}
	u.history = append([]historyItem{h}, u.history...)
	if len(u.history) > 200 {
		u.history = u.history[:200]
	}
	u.historyList.Refresh()
}

// --- file names

func safeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' {
			return '_'
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return "result"
	}
	return s
}

func preview(sql string, max int) string {
	if len([]rune(sql)) > max {
		return string([]rune(sql)[:max-1]) + "…"
	}
	return sql
}

// firstLine is the text up to the first line break (trimmed).
func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
