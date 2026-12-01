package pulse

import (
	"math"
	"strings"
	"testing"
	"time"

	"QNibbler/internal/resultset"
)

// row builds a result like the pulse query returns (nil = NULL).
func row(vals map[string]*string) *resultset.Result {
	cols := []string{"sampled_at", "conns", "active", "idle_in_tx", "max_conn", "commits", "rollbacks",
		"blks_hit", "blks_read", "rows_read", "rows_written", "temp_files", "deadlocks", "waiting_locks",
		"blocked", "longest_secs", "longest_pid", "longest_app", "oldest_xact", "wal_bytes", "standby",
		"lag_secs", "standbys", "all_stats"}
	r := &resultset.Result{Columns: cols}
	cells := make([]*string, len(cols))
	for i, c := range cols {
		cells[i] = vals[c]
	}
	r.AddRow(cells)
	return r
}

func s(v string) *string { return &v }

func base() map[string]*string {
	return map[string]*string{
		"conns": s("42"), "active": s("8"), "idle_in_tx": s("2"), "max_conn": s("100"),
		"commits": s("1000"), "rollbacks": s("10"), "blks_hit": s("9900"), "blks_read": s("100"),
		"rows_read": s("50000"), "rows_written": s("2000"), "temp_files": s("1"), "deadlocks": s("0"),
		"waiting_locks": s("0"), "blocked": s("0"), "oldest_xact": s("0"),
		"wal_bytes": s("1000000"), "standby": s("false"), "standbys": s("0"), "all_stats": s("true"),
	}
}

func TestComputeRates(t *testing.T) {
	t0 := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	a, err := ParseSample(row(base()), t0)
	if err != nil {
		t.Fatal(err)
	}
	first := Compute(nil, a)
	if first.Has[Transactions] || !first.Has[Connections] || first.Has[Replication] {
		t.Errorf("first point: %+v", first.Has)
	}
	if big, _, _ := Show(Transactions, first); big != "…" {
		t.Errorf("rate before the second sample: %q", big)
	}
	v := base()
	v["commits"], v["rollbacks"] = s("1200"), s("14")           // +200 +4 in 2 s
	v["blks_hit"], v["blks_read"] = s("11880"), s("120")        // +1980 hit, +20 read
	v["rows_written"], v["wal_bytes"] = s("2400"), s("3097152") // +400 rows, +2 MiB
	v["deadlocks"] = s("1")
	b, _ := ParseSample(row(v), t0.Add(2*time.Second))
	p := Compute(&a, b)
	if p.V[Transactions] != [2]float64{102, 2} {
		t.Errorf("transactions/s: %v", p.V[Transactions])
	}
	if math.Abs(p.V[CacheHit][0]-99.0) > 1e-9 || p.V[CacheHit][1] != 2000 {
		t.Errorf("cache hit: %v", p.V[CacheHit])
	}
	if p.V[Rows][1] != 200 || math.Abs(p.V[WALRate][0]-1048576) > 1 {
		t.Errorf("rows %v wal %v", p.V[Rows], p.V[WALRate])
	}
	if big, _, _ := Show(WALRate, p); big != "1.0 MB/s" {
		t.Errorf("wal text: %q", big)
	}
	if _, _, lvl := Show(TempDeadlocks, p); lvl != Warn {
		t.Error("a deadlock must warn")
	}
	// a counter reset (stats reset) gives 0, not a negative rate
	v["commits"] = s("5")
	c, _ := ParseSample(row(v), t0.Add(4*time.Second))
	if q := Compute(&b, c); q.V[Transactions][0] < 0 {
		t.Errorf("negative rate after a reset: %v", q.V[Transactions])
	}
}

func TestLevels(t *testing.T) {
	v := base()
	v["conns"], v["waiting_locks"], v["longest_secs"], v["longest_pid"] = s("97"), s("3"), s("4000"), s("4711")
	a, _ := ParseSample(row(v), time.Now())
	p := Compute(nil, a)
	for tile, want := range map[int]Level{Connections: Crit, Locks: Warn, Longest: Crit} {
		if _, _, lvl := Show(tile, p); lvl != want {
			t.Errorf("tile %s: level %d, want %d", Tiles[tile].Title, lvl, want)
		}
	}
	if big, detail, _ := Show(Longest, p); big != "1 h 06 m" || !strings.Contains(detail, "4711") {
		t.Errorf("longest: %q %q", big, detail)
	}
	// a standby: no WAL of its own, the lag is its own delay
	v = base()
	v["standby"], v["wal_bytes"], v["lag_secs"] = s("true"), nil, s("0.4")
	b, _ := ParseSample(row(v), time.Now())
	q := Compute(&b, b)
	if big, detail, _ := Show(WALRate, q); big != "–" || !strings.Contains(detail, "standby") {
		t.Errorf("standby wal: %q %q", big, detail)
	}
	if big, _, lvl := Show(Replication, q); big != "0.4 s" || lvl != Normal {
		t.Errorf("standby lag: %q %d", big, lvl)
	}
}

func TestHistory(t *testing.T) {
	h := &History{Keep: 10 * time.Second}
	t0 := time.Now()
	for i := 0; i < 20; i++ {
		p := Point{At: t0.Add(time.Duration(i) * time.Second)}
		p.V[Connections][0], p.Has[Connections] = float64(i), true
		h.Add(p)
	}
	if len(h.Points) != 11 || h.Points[0].V[Connections][0] != 9 {
		t.Errorf("kept %d points, first %v", len(h.Points), h.Points[0].V[Connections][0])
	}
	if s := h.Series(Replication, 0); !math.IsNaN(s[0]) {
		t.Error("no value must be NaN")
	}
	h.Keep = 5 * time.Second
	h.Trim()
	if len(h.Points) != 6 {
		t.Errorf("after shortening: %d points", len(h.Points))
	}
}

func TestFormats(t *testing.T) {
	cases := map[string]string{Count(1234567): "1,234,567", PerSecond(0.44): "0.4", PerSecond(2500000): "2.5M",
		Bytes(1536): "1.5 kB", Duration(75): "1 m 15 s", Duration(4000): "1 h 06 m"}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
