// Package locktree builds the "who blocks whom" tree of the Lock tree window:
// one query lists the sessions that wait for a lock and the sessions they wait
// for; the root causes (sessions that block others but wait for nobody) are on
// top, the sessions they hold up below them, as deep as the chains go. A cycle
// (a deadlock, which PostgreSQL ends itself after deadlock_timeout) is marked.
package locktree

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"QNibbler/internal/resultset"
)

// SQL lists the sessions that wait for a lock, and the sessions they wait for.
// Only sessions with wait_event_type 'Lock' are passed to pg_blocking_pids, so
// it stays cheap on a busy server.
const SQL = `with w as (
  select pid, pg_blocking_pids(pid) as blocked_by
  from pg_stat_activity
  where wait_event_type = 'Lock'),
ids as (
  select pid from w
  union
  select unnest(blocked_by) from w)
select a.pid, a.usename, a.application_name, a.client_addr::text as client, a.datname, a.state,
       extract(epoch from now() - a.state_change) as state_secs,
       extract(epoch from now() - a.xact_start) as xact_secs,
       extract(epoch from now() - a.query_start) as query_secs,
       a.query,
       w.blocked_by::text as blocked_by,
       (select l.mode || ' on ' || l.locktype || coalesce(' of ' || l.relation::regclass::text, '')
        from pg_locks l where l.pid = a.pid and not l.granted limit 1) as waits_for
from pg_stat_activity a
join ids on ids.pid = a.pid
left join w on w.pid = a.pid
where a.pid <> pg_backend_pid()`

// Session is one session in the tree.
type Session struct {
	Pid                            int
	User, App, Client, DB, State   string
	StateSecs, XactSecs, QuerySecs float64
	Query                          string
	BlockedBy                      []int
	WaitsFor                       string // "AccessExclusiveLock on lt"
}

// Waiting reports whether the session waits for another one.
func (s *Session) Waiting() bool { return len(s.BlockedBy) > 0 }

// Tree is the result.
type Tree struct {
	Sessions map[int]*Session
	Roots    []int         // root causes, most sessions held up first
	Children map[int][]int // blocker → the sessions waiting for it, longest wait first
	Deadlock map[int]bool  // sessions in a cycle
}

// Parse reads the rows of SQL.
func Parse(res *resultset.Result) (*Tree, error) {
	if res == nil {
		return nil, fmt.Errorf("no result")
	}
	col := map[string]int{}
	for i, c := range res.Columns {
		col[c] = i
	}
	if _, ok := col["blocked_by"]; !ok {
		return nil, fmt.Errorf("unexpected result of the lock tree query")
	}
	t := &Tree{Sessions: map[int]*Session{}, Children: map[int][]int{}, Deadlock: map[int]bool{}}
	for i := range res.Rows {
		get := func(name string) string {
			j, ok := col[name]
			if !ok || res.IsNull(i, j) {
				return ""
			}
			return res.Rows[i][j]
		}
		num := func(name string) float64 { f, _ := strconv.ParseFloat(get(name), 64); return f }
		pid, err := strconv.Atoi(get("pid"))
		if err != nil {
			continue
		}
		s := &Session{Pid: pid, User: get("usename"), App: get("application_name"), Client: get("client"),
			DB: get("datname"), State: get("state"), StateSecs: num("state_secs"), XactSecs: num("xact_secs"),
			QuerySecs: num("query_secs"), Query: get("query"), WaitsFor: get("waits_for"),
			BlockedBy: parsePids(get("blocked_by"))}
		t.Sessions[pid] = s
	}
	t.build()
	return t, nil
}

// parsePids reads "{205,209}".
func parsePids(s string) []int {
	s = strings.Trim(strings.TrimSpace(s), "{}")
	var out []int
	for _, p := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func (t *Tree) build() {
	for pid, s := range t.Sessions {
		for _, b := range s.BlockedBy {
			if _, known := t.Sessions[b]; known {
				t.Children[b] = append(t.Children[b], pid)
			}
		}
	}
	for b := range t.Children {
		kids := t.Children[b]
		sort.Slice(kids, func(i, j int) bool {
			a, c := t.Sessions[kids[i]], t.Sessions[kids[j]]
			if a.QuerySecs != c.QuerySecs {
				return a.QuerySecs > c.QuerySecs
			}
			return a.Pid < c.Pid
		})
	}
	// cycles: a session that can reach itself through the sessions it waits for
	for pid := range t.Sessions {
		if t.reaches(pid, pid, map[int]bool{}) {
			t.Deadlock[pid] = true
		}
	}
	// roots: block others but wait for nobody (in the set); for a cycle without
	// such a session, the lowest pid of the cycle stands in
	for pid, s := range t.Sessions {
		if len(t.Children[pid]) == 0 {
			continue
		}
		waits := false
		for _, b := range s.BlockedBy {
			if _, known := t.Sessions[b]; known {
				waits = true
			}
		}
		if !waits {
			t.Roots = append(t.Roots, pid)
		}
	}
	covered := map[int]bool{}
	for _, r := range t.Roots {
		t.mark(r, covered)
	}
	var cyc []int
	for pid := range t.Deadlock {
		cyc = append(cyc, pid)
	}
	sort.Ints(cyc)
	for _, pid := range cyc {
		if !covered[pid] {
			t.Roots = append(t.Roots, pid)
			t.mark(pid, covered)
		}
	}
	sort.Slice(t.Roots, func(i, j int) bool {
		a, b := t.HeldUp(t.Roots[i]), t.HeldUp(t.Roots[j])
		if a != b {
			return a > b
		}
		return t.Roots[i] < t.Roots[j]
	})
}

func (t *Tree) reaches(from, target int, seen map[int]bool) bool {
	for _, b := range t.Sessions[from].BlockedBy {
		if b == target {
			return true
		}
		if _, known := t.Sessions[b]; !known || seen[b] {
			continue
		}
		seen[b] = true
		if t.reaches(b, target, seen) {
			return true
		}
	}
	return false
}

func (t *Tree) mark(pid int, seen map[int]bool) {
	if seen[pid] {
		return
	}
	seen[pid] = true
	for _, c := range t.Children[pid] {
		t.mark(c, seen)
	}
}

// HeldUp: how many sessions wait, directly or further down, for pid.
func (t *Tree) HeldUp(pid int) int {
	seen := map[int]bool{}
	t.mark(pid, seen)
	return len(seen) - 1
}

// Waiting: the number of sessions that wait for a lock.
func (t *Tree) Waiting() int {
	n := 0
	for _, s := range t.Sessions {
		if s.Waiting() {
			n++
		}
	}
	return n
}

// LongestWait: the longest time a session has been waiting (seconds).
func (t *Tree) LongestWait() float64 {
	m := 0.0
	for _, s := range t.Sessions {
		if s.Waiting() {
			m = math.Max(m, s.QuerySecs)
		}
	}
	return m
}

// Summary: "2 root causes · 7 sessions waiting · longest wait 4 m 12 s".
func (t *Tree) Summary() string {
	if len(t.Roots) == 0 {
		return "No session is waiting for a lock"
	}
	s := fmt.Sprintf("%s · %s waiting · longest wait %s", plural(len(t.Roots), "root cause"),
		plural(t.Waiting(), "session"), Duration(t.LongestWait()))
	if len(t.Deadlock) > 0 {
		s += " · deadlock: PostgreSQL ends it after deadlock_timeout"
	}
	return s
}

// Lock describes what a session waits for in plain words. waitsFor is
// "<mode> on <locktype>[ of <table>]", e.g. "ExclusiveLock on tuple of public.t".
func Lock(waitsFor string) string {
	mode, what, ok := strings.Cut(waitsFor, " on ")
	if !ok {
		return waitsFor
	}
	kind, table, _ := strings.Cut(what, " of ")
	switch kind {
	case "transactionid":
		return "a row that another transaction changed"
	case "tuple":
		if table != "" {
			return "its turn for a row of " + table + " (another session waits for it first)"
		}
		return "its turn for a row (another session waits for it first)"
	case "relation":
		switch mode {
		case "AccessExclusiveLock":
			return "sole access to table " + table
		case "AccessShareLock":
			return "read access to table " + table
		case "RowExclusiveLock":
			return "write access to table " + table
		}
		return "a " + mode + " on table " + table
	case "extend":
		return "room to grow table " + table
	case "page":
		return "a page of table " + table
	case "advisory":
		return "an advisory lock"
	case "virtualxid":
		return "another transaction to end"
	case "object", "userlock", "spectoken", "frozenid":
		return "a " + mode + " (" + kind + ")"
	}
	return waitsFor
}

// Label is the line of a session in the tree.
func (t *Tree) Label(pid int, root bool) string {
	s := t.Sessions[pid]
	if s == nil {
		return fmt.Sprintf("pid %d", pid)
	}
	parts := []string{fmt.Sprintf("pid %d", s.Pid)}
	if s.User != "" {
		parts = append(parts, s.User)
	}
	if s.App != "" {
		parts = append(parts, s.App)
	}
	if root {
		switch {
		case strings.HasPrefix(s.State, "idle in transaction"):
			parts = append(parts, s.State+" "+Duration(s.StateSecs))
		case s.State == "active":
			parts = append(parts, "active "+Duration(s.QuerySecs))
		case s.State != "":
			parts = append(parts, s.State)
		}
		parts = append(parts, "blocks "+plural(t.HeldUp(pid), "session"))
	} else {
		w := "waits " + Duration(s.QuerySecs)
		if s.WaitsFor != "" {
			w += " for " + Lock(s.WaitsFor)
		}
		parts = append(parts, w)
	}
	label := strings.Join(parts, " · ")
	if t.Deadlock[pid] {
		label += " · deadlock"
	}
	return label
}

// Field is one line of the detail grid under the tree.
type Field struct{ Name, Value string }

// Fields are the details of a session, for the grid under the tree.
func (t *Tree) Fields(pid int) []Field {
	s := t.Sessions[pid]
	if s == nil {
		return nil
	}
	f := []Field{{"Pid", strconv.Itoa(s.Pid)}, {"User", orDash(s.User)}, {"Database", orDash(s.DB)}}
	if s.App != "" {
		f = append(f, Field{"Application", s.App})
	}
	if s.Client != "" {
		f = append(f, Field{"Client", s.Client})
	}
	state := orDash(s.State)
	if strings.HasPrefix(s.State, "idle in transaction") {
		state += " for " + Duration(s.StateSecs)
	}
	f = append(f, Field{"State", state})
	if s.XactSecs > 0 {
		f = append(f, Field{"Transaction open", Duration(s.XactSecs)})
	}
	if s.Waiting() {
		f = append(f, Field{"Waiting", Duration(s.QuerySecs)})
		if s.WaitsFor != "" {
			w := Lock(s.WaitsFor)
			if w != s.WaitsFor {
				w += "  (" + s.WaitsFor + ")"
			}
			f = append(f, Field{"Waits for", w})
		}
		ids := make([]string, len(s.BlockedBy))
		for i, p := range s.BlockedBy {
			ids[i] = "pid " + strconv.Itoa(p)
		}
		f = append(f, Field{"Blocked by", strings.Join(ids, ", ")})
	}
	if n := t.HeldUp(pid); n > 0 {
		f = append(f, Field{"Blocks", plural(n, "session")})
	}
	if t.Deadlock[pid] {
		f = append(f, Field{"Deadlock", "yes: PostgreSQL ends one of these sessions after deadlock_timeout"})
	}
	label := "Query"
	if s.State != "active" {
		label = "Last query" // an idle session shows the query it ran last
	}
	f = append(f, Field{label, orDash(strings.TrimSpace(s.Query))})
	return f
}

// Detail is the details of a session as "Name: value" lines.
func (t *Tree) Detail(pid int) string {
	var b strings.Builder
	for _, f := range t.Fields(pid) {
		fmt.Fprintf(&b, "%s: %s\n", f.Name, f.Value)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// Duration: 4.2 → "4 s", 252 → "4 m 12 s", 4000 → "1 h 06 m".
func Duration(sec float64) string {
	switch {
	case sec < 60:
		return fmt.Sprintf("%.0f s", sec)
	case sec < 3600:
		return fmt.Sprintf("%d m %02d s", int(sec)/60, int(sec)%60)
	}
	return fmt.Sprintf("%d h %02d m", int(sec)/3600, int(sec)%3600/60)
}
