// Package pulse is the logic of the Server pulse window: one small query
// samples the server's vital signs; the difference between two samples gives
// rates (transactions, rows, WAL per second, cache hit in the interval); a
// history in memory keeps the last minutes for the sparklines. Nothing is
// stored on disk.
package pulse

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"QNibbler/internal/resultset"
)

// SQL samples everything in one statement (a few milliseconds). Columns that do
// not apply (no WAL on a standby, no replication, no running query) are NULL.
const SQL = `select now() as sampled_at,
       a.conns, a.active, a.idle_in_tx,
       current_setting('max_connections')::int as max_conn,
       d.commits, d.rollbacks, d.blks_hit, d.blks_read,
       d.rows_read, d.rows_written, d.temp_files, d.deadlocks,
       (select count(*) from pg_locks where not granted) as waiting_locks,
       (select count(*) from pg_stat_activity where cardinality(pg_blocking_pids(pid)) > 0) as blocked,
       q.secs as longest_secs, q.pid as longest_pid, q.app as longest_app,
       a.oldest_xact,
       case when pg_is_in_recovery() then null
            else pg_wal_lsn_diff(pg_current_wal_lsn(), '0/0') end as wal_bytes,
       pg_is_in_recovery() as standby,
       case when pg_is_in_recovery()
            then extract(epoch from now() - pg_last_xact_replay_timestamp())
            else (select max(extract(epoch from replay_lag)) from pg_stat_replication) end as lag_secs,
       (select count(*) from pg_stat_replication) as standbys,
       pg_has_role('pg_read_all_stats', 'member') as all_stats
from (select count(*) as conns,
             count(*) filter (where state = 'active') as active,
             count(*) filter (where state like 'idle in transaction%') as idle_in_tx,
             coalesce(max(extract(epoch from now() - xact_start)) filter (where pid <> pg_backend_pid()), 0) as oldest_xact
      from pg_stat_activity
      where backend_type = 'client backend') a,
     (select sum(xact_commit) as commits, sum(xact_rollback) as rollbacks,
             sum(blks_hit) as blks_hit, sum(blks_read) as blks_read,
             sum(tup_returned + tup_fetched) as rows_read,
             sum(tup_inserted + tup_updated + tup_deleted) as rows_written,
             sum(temp_files) as temp_files, sum(deadlocks) as deadlocks
      from pg_stat_database) d
     left join lateral (
       select extract(epoch from now() - query_start) as secs, pid, application_name as app
       from pg_stat_activity
       where state = 'active' and backend_type = 'client backend' and pid <> pg_backend_pid()
       order by query_start
       limit 1) q on true`

// Sample is one reading of the server.
type Sample struct {
	At                             time.Time
	Conns, Active, IdleTx, MaxConn float64
	Commits, Rollbacks             float64 // counters since the statistics were reset
	BlksHit, BlksRead              float64
	RowsRead, RowsWritten          float64
	TempFiles, Deadlocks           float64
	Waiting, Blocked               float64
	Longest                        float64 // seconds of the longest running query (0: none)
	LongestPid, LongestApp         string
	OldestXact                     float64 // seconds of the oldest open transaction
	WAL                            float64 // bytes
	HasWAL                         bool    // false on a standby
	Standby                        bool
	Lag                            float64 // seconds
	HasLag                         bool
	Standbys                       float64
	AllStats                       bool // pg_read_all_stats or superuser: sees every session
}

// ParseSample reads the row of SQL.
func ParseSample(res *resultset.Result, at time.Time) (Sample, error) {
	s := Sample{At: at}
	if res == nil || len(res.Rows) != 1 {
		return s, fmt.Errorf("the pulse query returned no row")
	}
	col := map[string]int{}
	for i, c := range res.Columns {
		col[c] = i
	}
	num := func(name string) (float64, bool) {
		i, ok := col[name]
		if !ok || res.IsNull(0, i) {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(res.Rows[0][i]), 64)
		return f, err == nil
	}
	n := func(name string) float64 { f, _ := num(name); return f }
	text := func(name string) string {
		if i, ok := col[name]; ok && !res.IsNull(0, i) {
			return res.Rows[0][i]
		}
		return ""
	}
	if _, ok := col["conns"]; !ok {
		return s, fmt.Errorf("unexpected result of the pulse query")
	}
	s.Conns, s.Active, s.IdleTx, s.MaxConn = n("conns"), n("active"), n("idle_in_tx"), n("max_conn")
	s.Commits, s.Rollbacks = n("commits"), n("rollbacks")
	s.BlksHit, s.BlksRead = n("blks_hit"), n("blks_read")
	s.RowsRead, s.RowsWritten = n("rows_read"), n("rows_written")
	s.TempFiles, s.Deadlocks = n("temp_files"), n("deadlocks")
	s.Waiting, s.Blocked = n("waiting_locks"), n("blocked")
	s.Longest, s.LongestPid, s.LongestApp = n("longest_secs"), text("longest_pid"), text("longest_app")
	s.OldestXact = n("oldest_xact")
	s.WAL, s.HasWAL = num("wal_bytes")
	s.Standby = text("standby") == "true"
	s.Lag, s.HasLag = num("lag_secs")
	s.Standbys = n("standbys")
	s.AllStats = text("all_stats") == "true"
	return s, nil
}

// Tile numbers.
const (
	Connections = iota
	Transactions
	CacheHit
	Locks
	Longest
	Replication
	Rows
	WALRate
	TempDeadlocks
	NumTiles
)

// Level is the colour of a tile.
type Level int

const (
	Normal Level = iota
	Warn
	Crit
)

// Point is what the tiles show at one moment: up to two values per tile
// (e.g. rows read and written). Has is false where there is no value
// (the first sample of a rate, no replication, ...).
type Point struct {
	At   time.Time
	V    [NumTiles][2]float64
	Has  [NumTiles]bool
	Last Sample
}

// rate: counter difference per second; a reset counter gives 0.
func rate(prev, cur, dt float64) float64 {
	if dt <= 0 || cur < prev {
		return 0
	}
	return (cur - prev) / dt
}

// Compute turns two samples into a point. prev may be nil (the first sample:
// gauges only, no rates yet).
func Compute(prev *Sample, cur Sample) Point {
	p := Point{At: cur.At, Last: cur}
	set := func(t int, a, b float64) { p.V[t], p.Has[t] = [2]float64{a, b}, true }
	set(Connections, cur.Conns, cur.IdleTx)
	set(Locks, cur.Waiting, cur.Blocked)
	set(Longest, cur.Longest, cur.OldestXact)
	if cur.HasLag {
		set(Replication, cur.Lag, cur.Standbys)
	}
	if prev == nil {
		return p
	}
	dt := cur.At.Sub(prev.At).Seconds()
	if dt <= 0 {
		return p
	}
	set(Transactions, rate(prev.Commits, cur.Commits, dt)+rate(prev.Rollbacks, cur.Rollbacks, dt), rate(prev.Rollbacks, cur.Rollbacks, dt))
	if dh, dr := cur.BlksHit-prev.BlksHit, cur.BlksRead-prev.BlksRead; dh >= 0 && dr >= 0 && dh+dr > 0 {
		set(CacheHit, 100*dh/(dh+dr), dh+dr)
	}
	set(Rows, rate(prev.RowsRead, cur.RowsRead, dt), rate(prev.RowsWritten, cur.RowsWritten, dt))
	if cur.HasWAL && prev.HasWAL {
		set(WALRate, rate(prev.WAL, cur.WAL, dt), 0)
	}
	set(TempDeadlocks, math.Max(cur.TempFiles-prev.TempFiles, 0), math.Max(cur.Deadlocks-prev.Deadlocks, 0))
	return p
}

// History keeps the points of the last Keep.
type History struct {
	Keep   time.Duration
	Points []Point
}

// Add appends a point and drops the ones older than Keep.
func (h *History) Add(p Point) {
	h.Points = append(h.Points, p)
	h.Trim()
}

// Trim drops points older than Keep (after Keep was made shorter).
func (h *History) Trim() {
	if len(h.Points) == 0 || h.Keep <= 0 {
		return
	}
	cut := h.Points[len(h.Points)-1].At.Add(-h.Keep)
	i := 0
	for i < len(h.Points) && h.Points[i].At.Before(cut) {
		i++
	}
	h.Points = append(h.Points[:0], h.Points[i:]...)
}

// Last is the newest point (ok false when empty).
func (h *History) Last() (Point, bool) {
	if len(h.Points) == 0 {
		return Point{}, false
	}
	return h.Points[len(h.Points)-1], true
}

// Series gives value k of a tile over the history; NaN where there is none.
func (h *History) Series(tile, k int) []float64 {
	out := make([]float64, len(h.Points))
	for i, p := range h.Points {
		out[i] = math.NaN()
		if p.Has[tile] {
			out[i] = p.V[tile][k]
		}
	}
	return out
}

// Tile describes one tile of the window.
type Tile struct {
	Title  string
	See    string // the query in the library that goes deeper
	Second bool   // the sparkline has a second line
}

// Tiles in display order (3 × 3).
var Tiles = [NumTiles]Tile{
	Connections:   {"Connections", "Activity / Active queries", false},
	Transactions:  {"Transactions/s", "Performance / Transactions per database", false},
	CacheHit:      {"Cache hit (interval)", "Performance / Cache hit ratio per database", false},
	Locks:         {"Waiting locks", "Activity / Blocked sessions", false},
	Longest:       {"Longest query", "Activity / Long running queries (> 1 minute)", false},
	Replication:   {"Replication lag", "Replication / Standby servers", false},
	Rows:          {"Rows/s read · written", "Performance / Most active tables", true},
	WALRate:       {"WAL/s", "Replication / WAL archiver", false},
	TempDeadlocks: {"Temp files · deadlocks", "Performance / Temp files and deadlocks per database", true},
}

// Show gives the big text, the line under the sparkline and the level of a tile.
func Show(tile int, p Point) (big, detail string, lvl Level) {
	s := p.Last
	if !p.Has[tile] {
		switch tile {
		case Replication:
			return "–", "no standby servers", Normal
		case WALRate:
			if s.Standby {
				return "–", "this is a standby: no WAL of its own", Normal
			}
		case CacheHit:
			return "–", "no blocks read in this interval", Normal
		}
		return "…", "measuring: the next sample gives the rate", Normal
	}
	v := p.V[tile]
	switch tile {
	case Connections:
		big = fmt.Sprintf("%s / %s", Count(v[0]), Count(s.MaxConn))
		detail = fmt.Sprintf("%s active · %s idle in transaction", Count(s.Active), Count(s.IdleTx))
		if s.MaxConn > 0 {
			switch pct := 100 * v[0] / s.MaxConn; {
			case pct > 95:
				lvl = Crit
			case pct > 80:
				lvl = Warn
			}
		}
	case Transactions:
		big = PerSecond(v[0])
		detail = PerSecond(v[1]) + " rollbacks/s"
	case CacheHit:
		big = fmt.Sprintf("%.1f %%", v[0])
		detail = Count(v[1]) + " blocks in the interval"
		if v[1] >= 1000 { // too few blocks say nothing
			switch {
			case v[0] < 90:
				lvl = Crit
			case v[0] < 99:
				lvl = Warn
			}
		}
	case Locks:
		big = Count(v[0])
		detail = Count(v[1]) + " sessions blocked"
		switch {
		case v[0] > 10:
			lvl = Crit
		case v[0] > 0:
			lvl = Warn
		}
	case Longest:
		if v[0] <= 0 {
			big, detail = "–", "no query running"
		} else {
			big = Duration(v[0])
			detail = "pid " + s.LongestPid
			if s.LongestApp != "" {
				detail += " · " + s.LongestApp
			}
		}
		if v[1] > 0 {
			detail += " · oldest transaction " + Duration(v[1])
		}
		switch {
		case v[0] > 600:
			lvl = Crit
		case v[0] > 60:
			lvl = Warn
		}
	case Replication:
		big = Duration(v[0])
		if s.Standby {
			detail = "this standby is behind its primary"
		} else {
			detail = Count(v[1]) + " standby servers"
		}
		switch {
		case v[0] > 60:
			lvl = Crit
		case v[0] > 10:
			lvl = Warn
		}
	case Rows:
		big = PerSecond(v[0])
		detail = "read · " + PerSecond(v[1]) + " written"
	case WALRate:
		big = Bytes(v[0]) + "/s"
		detail = "WAL written per second"
	case TempDeadlocks:
		big = fmt.Sprintf("%s · %s", Count(v[0]), Count(v[1]))
		detail = "new temp files · deadlocks in the interval"
		if v[1] > 0 {
			lvl = Warn
		}
	}
	return big, detail, lvl
}

// Count: 1234 → "1,234".
func Count(v float64) string {
	s := strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

// PerSecond: 0.4 → "0.4", 1234 → "1,234", 2500000 → "2.5M".
func PerSecond(v float64) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case v >= 100:
		return Count(v)
	case v >= 10:
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

// Bytes: 1536 → "1.5 kB".
func Bytes(v float64) string {
	units := []string{"B", "kB", "MB", "GB", "TB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f B", v)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// Duration: 0.4 → "0.4 s", 75 → "1 m 15 s", 4000 → "1 h 06 m".
func Duration(sec float64) string {
	switch {
	case sec < 10:
		return fmt.Sprintf("%.1f s", sec)
	case sec < 60:
		return fmt.Sprintf("%.0f s", sec)
	case sec < 3600:
		return fmt.Sprintf("%d m %02d s", int(sec)/60, int(sec)%60)
	}
	return fmt.Sprintf("%d h %02d m", int(sec)/3600, int(sec)%3600/60)
}
