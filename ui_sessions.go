package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"

	"QNibbler/internal/resultset"
)

// Cancel or terminate a session from a result that has a pid column (Active
// queries, Long running queries, Idle in transaction, Blocked sessions, or
// any own query). The pid is taken from the row when it is clicked, so a
// refresh that reorders the rows cannot make the action hit another session.
// Every action asks first, refuses QNibbler's own session, and is recorded
// in the history. pg_cancel_backend and pg_terminate_backend also work in a
// read-only session: they do not change data.

// pidColumns are the column names that hold a backend pid, in order of preference.
var pidColumns = []string{"pid", "blocked_pid"}

func pidColumn(res *resultset.Result) int {
	if !res.HasColumns() {
		return -1
	}
	for _, want := range pidColumns {
		for j, c := range res.Columns {
			if strings.EqualFold(c, want) {
				return j
			}
		}
	}
	return -1
}

// sessionPick is the session of the clicked row.
type sessionPick struct {
	pid                       int
	user, db, state, query    string
	application, runningSince string
}

func (s *sessionPick) describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "pid %d", s.pid)
	for _, kv := range [][2]string{{"user", s.user}, {"database", s.db}, {"application", s.application},
		{"state", s.state}, {"running for", s.runningSince}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, " · %s %s", kv[0], kv[1])
		}
	}
	if s.query != "" {
		b.WriteString("\n\n" + preview(oneLine(s.query), 300))
	}
	return b.String()
}

// updateSessionTools forgets the picked session after a new result (keepPick:
// a refresh of the same query keeps it). The session actions themselves are in
// the right-click menu of the grid.
func (u *appUI) updateSessionTools(keepPick bool) {
	if pidColumn(u.master.res) < 0 || !keepPick {
		u.picked = nil
	}
}

// pickSession remembers the session of master row i.
func (u *appUI) pickSession(i int) {
	res := u.master.res
	col := pidColumn(res)
	if col < 0 || i < 0 || i >= len(res.Rows) {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(res.Cell(i, col)))
	if err != nil || pid <= 0 || res.IsNull(i, col) {
		u.picked = nil
		return
	}
	get := func(names ...string) string {
		for _, n := range names {
			for j, c := range res.Columns {
				if strings.EqualFold(c, n) && !res.IsNull(i, j) {
					return res.Cell(i, j)
				}
			}
		}
		return ""
	}
	u.picked = &sessionPick{
		pid:          pid,
		user:         get("usename", "user", "blocked_user"),
		db:           get("datname", "database"),
		state:        get("state"),
		application:  get("application_name"),
		runningSince: get("running_for", "waiting_for", "idle_for", "transaction_age"),
		query:        get("query", "last_query", "blocked_query"),
	}
}

// signalSession cancels the query of, or terminates, the picked session.
func (u *appUI) signalSession(terminate bool) {
	u.signalPick(u.picked, terminate, u.w, nil)
}

// signalPick cancels the query of, or terminates, session s after a
// confirmation shown in win; after (if not nil) runs when it was done.
func (u *appUI) signalPick(s *sessionPick, terminate bool, win fyne.Window, after func()) {
	if s == nil {
		return
	}
	if !u.connected() {
		dialog.ShowError(errNoSession, win)
		return
	}
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	title, action, effect, fn := "Cancel query", "Cancel the running query of this session?",
		"The query stops with an error; the session stays connected.", "pg_cancel_backend"
	if terminate {
		title, action, effect, fn = "Terminate session", "Terminate this session?",
			"The connection is closed and its open transaction is rolled back.\nThe application on the other side gets an error and has to reconnect.",
			"pg_terminate_backend"
	}
	if u.isProduction() {
		effect += "\n\nThis is the PRODUCTION server " + u.connProfile.Name + "."
	}
	d := dialog.NewConfirm(title, action+"\n\n"+s.describe()+"\n\n"+effect, func(ok bool) {
		if ok {
			u.runSignal(s, fn, terminate, win, after)
		}
	}, win)
	d.SetConfirmText(title)
	d.SetDismissText("Keep it")
	d.Show()
}

func (u *appUI) runSignal(s *sessionPick, fn string, terminate bool, win fyne.Window, after func()) {
	// the pid is a number put in by strconv: no text from the result reaches the SQL
	sql := fmt.Sprintf("select case when %d = pg_backend_pid() then null else %s(%d) end as done",
		s.pid, fn, s.pid)
	sess := u.sess
	u.setBusy(true, fmt.Sprintf("Signalling pid %d…", s.pid))
	go func() {
		res, err := sess.Run(context.Background(), sql, 1)
		fyne.Do(func() {
			u.setBusy(false, "")
			u.addHistory(sql, res, err)
			if err != nil {
				dialog.ShowError(fmt.Errorf("pid %d: %v", s.pid, err), win)
				return
			}
			what := "Cancel request sent to pid %d"
			if terminate {
				what = "Session pid %d terminated"
			}
			switch {
			case len(res.Rows) == 1 && res.IsNull(0, 0):
				dialog.ShowInformation("Not done", fmt.Sprintf("pid %d is QNibbler's own session: it is not stopped.", s.pid), win)
				return
			case len(res.Rows) == 1 && res.Cell(0, 0) == "true":
				u.setStatus(fmt.Sprintf(what, s.pid))
			default:
				dialog.ShowInformation("Not done", fmt.Sprintf("pid %d was not signalled: the session no longer exists.", s.pid), win)
			}
			u.picked = nil
			if after != nil {
				after()
			}
			if u.refreshEvery == 0 { // show the new state once
				time.AfterFunc(700*time.Millisecond, func() { fyne.Do(func() { u.refreshNow(0) }) })
			}
		})
	}()
}
