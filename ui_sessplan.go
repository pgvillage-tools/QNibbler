package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/nibbler"
	"QNibbler/internal/pg"
	"QNibbler/internal/plan"
	"QNibbler/internal/sqlfmt"
	"QNibbler/internal/sqlguard"
)

// Explain the query of a session: from a row with a pid, open the plan of
// that session's (last) query in a window of its own. QNibbler fetches the
// full query text from pg_stat_activity (results often show it shortened),
// explains it without running it (no ANALYZE), uses GENERIC_PLAN for $1-style
// parameters (PostgreSQL 16 and later), and connects briefly to the
// session's database when that is not the database QNibbler is connected to.

type sessionQuery struct {
	pid                    int
	query, db, user, state string
	curDB                  string
	version                int // server_version_num
	maxLen                 int // track_activity_query_size in bytes
}

// explainSession explains the query of session pid.
func (u *appUI) explainSession(pid int) {
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	sess := u.sess
	u.setBusy(true, fmt.Sprintf("Explaining the query of pid %d…", pid))
	go func() {
		sq, p, err := explainOfSession(sess, pid)
		fyne.Do(func() {
			u.setBusy(false, "")
			if err != nil {
				u.mascot.set(nibbler.Shock)
				dialog.ShowInformation(fmt.Sprintf("Explain query of pid %d", pid), err.Error(), u.w)
				return
			}
			u.mascot.set(nibbler.Hop)
			u.showSessionPlan(sq, p)
		})
	}()
}

func explainOfSession(sess *pg.Session, pid int) (sessionQuery, *plan.Plan, error) {
	sq := sessionQuery{pid: pid}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := sess.Run(ctx, fmt.Sprintf(`select a.query, a.datname, a.usename, a.state,
       current_database(), current_setting('server_version_num'),
       (select setting from pg_settings where name = 'track_activity_query_size')
from pg_stat_activity a where a.pid = %d`, pid), 1)
	if err != nil {
		return sq, nil, err
	}
	if len(res.Rows) == 0 {
		return sq, nil, fmt.Errorf("session %d has ended: there is no query to explain any more", pid)
	}
	cell := func(i int) string {
		if res.IsNull(0, i) {
			return ""
		}
		return res.Rows[0][i]
	}
	sq.query, sq.db, sq.user, sq.state, sq.curDB = strings.TrimSpace(cell(0)), cell(1), cell(2), cell(3), cell(4)
	sq.version, _ = strconv.Atoi(cell(5))
	sq.maxLen, _ = strconv.Atoi(cell(6))
	switch {
	case sq.query == "" || strings.HasPrefix(sq.query, "<insufficient privilege>"):
		return sq, nil, fmt.Errorf("the query of session %d is not visible to this user (it needs pg_read_all_stats, or the same user)", pid)
	case sqlguard.Statements(sq.query) != 1:
		return sq, nil, fmt.Errorf("the session's query text holds more than one statement; Explain works on one statement:\n\n%s", preview(sq.query, 400))
	}
	if sq.maxLen > 0 && len(sq.query) >= sq.maxLen-1 {
		return sq, nil, fmt.Errorf("the server shortened this query text to %d bytes (track_activity_query_size), so it cannot be explained. "+
			"Raise track_activity_query_size (needs a restart) to see longer queries.\n\n%s", sq.maxLen, preview(sq.query, 400))
	}
	opts := "FORMAT JSON, VERBOSE"
	if sqlfmt.HasParams(sq.query) {
		if sq.version < 160000 {
			return sq, nil, fmt.Errorf("this query uses parameters ($1, $2, …) sent by the application. "+
				"PostgreSQL 16 and later can explain such a query (GENERIC_PLAN); this server is older.\n\n%s", preview(sq.query, 400))
		}
		opts += ", GENERIC_PLAN"
	}
	explain := "EXPLAIN (" + opts + ") " + sqlguard.TrimTrailingSemicolons(sq.query)

	run := sess
	if sq.db != "" && sq.db != sq.curDB {
		// the plan can only be made in the session's own database
		params := sess.Params()
		params.Database, params.ReadOnly = sq.db, true
		other, err := pg.Connect(ctx, params)
		if err != nil {
			return sq, nil, fmt.Errorf("the session works in database %s; connecting to it failed: %v", sq.db, err)
		}
		defer other.Close(context.Background())
		run = other
	}
	res, err = run.Run(ctx, explain, 0)
	if err != nil {
		return sq, nil, fmt.Errorf("PostgreSQL could not explain this query: %v\n\n%s", err, preview(sq.query, 400))
	}
	p, err := planFrom(res)
	if err != nil {
		return sq, nil, err
	}
	return sq, p, nil
}

// showSessionPlan opens the plan in a window of its own.
func (u *appUI) showSessionPlan(sq sessionQuery, p *plan.Plan) {
	w := u.a.NewWindow(fmt.Sprintf("Plan of pid %d – %s", sq.pid, sq.db))
	w.SetIcon(appIcon)
	about := widget.NewLabel(fmt.Sprintf("Session %d · %s · database %s · %s. The plan PostgreSQL makes now, with the current statistics; the session may have used another one. The query is not run.",
		sq.pid, sq.user, sq.db, orDefault(sq.state, "state unknown")))
	about.Wrapping = fyne.TextWrapWord
	about.Importance = widget.LowImportance
	query := widget.NewLabel(oneLine(sq.query))
	query.Truncation = fyne.TextTruncateEllipsis
	query.TextStyle = fyne.TextStyle{Monospace: true}
	full := sq.query
	copyQ := widget.NewButtonWithIcon("Copy query", theme.ContentCopyIcon(), func() {
		w.Clipboard().SetContent(full)
	})
	toEditor := widget.NewButtonWithIcon("To the SQL tab", theme.DocumentCreateIcon(), func() {
		u.current = nil
		u.tree.UnselectAll()
		u.editor.SetText(full)
		u.queryTitle.SetText(fmt.Sprintf("Query of session %d", sq.pid))
		u.queryDesc.SetText("Taken from pg_stat_activity. Run it only if you know what it does.")
		u.tabs.Select(u.tabSQL)
		u.w.RequestFocus()
	})
	top := container.NewVBox(about,
		container.NewBorder(nil, nil, nil, container.NewHBox(copyQ, toEditor), query),
		widget.NewSeparator())
	w.SetContent(container.NewBorder(top, nil, nil, nil, u.newPlanView(p, w, nil)))
	w.Resize(fyne.NewSize(1100, 720))
	w.Show()
	u.setStatus(fmt.Sprintf("Plan of pid %d: %s", sq.pid, p.Summary()))
}
