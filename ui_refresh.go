package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/sqlguard"
)

// Auto-refresh: the last query that ran is run again every few seconds, so a
// query like Active queries or Locks stays live. It is a setting of this
// session only (never saved), refreshes read-only queries only, skips a beat
// while something else runs, and keeps sorting, column widths, scroll
// position, the tab and the chart choices. Refreshes are not added to the
// history.

var refreshChoices = []struct {
	label string
	every time.Duration
}{
	{"Refresh: off", 0},
	{"Refresh every 5 s", 5 * time.Second},
	{"Refresh every 10 s", 10 * time.Second},
	{"Refresh every 30 s", 30 * time.Second},
	{"Refresh every 60 s", 60 * time.Second},
}

func (u *appUI) newRefreshSelect() *widget.Select {
	var labels []string
	for _, c := range refreshChoices {
		labels = append(labels, c.label)
	}
	sel := widget.NewSelect(labels, func(label string) {
		if u.suppress {
			return
		}
		for _, c := range refreshChoices {
			if c.label == label {
				u.setAutoRefresh(c.every, "")
			}
		}
	})
	u.suppress = true
	sel.SetSelected(refreshChoices[0].label)
	u.suppress = false
	return sel
}

// setAutoRefresh switches auto-refresh on (every > 0) or off; msg, when
// given, goes to the status bar.
func (u *appUI) setAutoRefresh(every time.Duration, msg string) {
	if u.refreshStop != nil {
		close(u.refreshStop)
		u.refreshStop = nil
	}
	u.refreshEvery = every
	label := refreshChoices[0].label
	for _, c := range refreshChoices {
		if c.every == every {
			label = c.label
		}
	}
	if u.refreshSel != nil && u.refreshSel.Selected != label {
		u.suppress = true
		u.refreshSel.SetSelected(label)
		u.suppress = false
	}
	if every > 0 {
		stop := make(chan struct{})
		u.refreshStop = stop
		go func() {
			t := time.NewTicker(every)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					fyne.Do(u.refreshTick)
				}
			}
		}()
		if msg == "" {
			if u.lastSQL == "" {
				msg = fmt.Sprintf("Auto-refresh every %s: run a query and it stays up to date", shortDur(every))
			} else {
				msg = fmt.Sprintf("Auto-refresh every %s of the last query", shortDur(every))
			}
		}
	} else if msg == "" {
		msg = "Auto-refresh off"
	}
	u.setStatus(msg)
}

// autoRefreshOff switches auto-refresh off when it is on (Stop, disconnect).
func (u *appUI) autoRefreshOff(msg string) {
	if u.refreshEvery > 0 {
		u.setAutoRefresh(0, msg)
	}
}

// shortDur: "5 s", "1 min".
func shortDur(d time.Duration) string {
	if d%time.Minute == 0 {
		return fmt.Sprintf("%d min", int(d/time.Minute))
	}
	return fmt.Sprintf("%d s", int(d/time.Second))
}

// refreshTick runs the last query again, when nothing else is running.
func (u *appUI) refreshTick() {
	if u.refreshEvery > 0 {
		u.refreshNow(u.refreshEvery)
	}
}

// refreshNow runs the last query again once; every > 0 marks a tick of
// auto-refresh (0 = a one-off refresh, e.g. after cancelling a session).
func (u *appUI) refreshNow(every time.Duration) {
	if u.busy || u.refreshing || !u.connected() || strings.TrimSpace(u.lastSQL) == "" {
		return
	}
	if u.explainShown {
		if every > 0 {
			u.setStatus("Auto-refresh paused: an Explain plan is shown — run a query to continue")
		}
		return
	}
	if sqlguard.Classify(u.lastSQL) != sqlguard.Read {
		u.setAutoRefresh(0, "Auto-refresh stopped: the last statement can change something, so it is not repeated")
		return
	}
	sql, node, gen := u.lastSQL, u.lastNode, u.runGen
	sess, maxRows := u.sess, u.cfg.MaxRows
	u.refreshing = true
	go func() {
		res, err := sess.Run(context.Background(), sql, maxRows)
		fyne.Do(func() {
			u.refreshing = false
			if gen != u.runGen || (every > 0 && u.refreshEvery == 0) {
				return // another query was run meanwhile, or auto-refresh was switched off
			}
			if err != nil {
				u.master.setMessage("Auto-refresh: "+err.Error(), true)
				u.setStatus("Auto-refresh failed: " + oneLine(err.Error()))
				if !sess.Alive() {
					u.autoRefreshOff("")
					u.connectionLost()
				}
				return
			}
			if !u.master.refreshResult(res) {
				// the columns changed: show it as a new result, without switching tabs
				u.master.setResult(sql, res)
				u.setupDetail(node)
				u.updateChartControls(node)
				u.updateSessionTools(false)
			} else {
				u.drawChart()
				u.updateSessionTools(true)
			}
			u.refreshButtons()
			if every > 0 {
				u.setStatus(fmt.Sprintf("Auto-refresh every %s · %s · %s", shortDur(every), time.Now().Format("15:04:05"), res.Summary()))
			} else {
				u.setStatus("Refreshed · " + res.Summary())
			}
			if line, st, ok := statusLine(node, sql, res); ok {
				u.setStatusLevel(line+" · "+u.status.Text, st)
			}
		})
	}()
}
