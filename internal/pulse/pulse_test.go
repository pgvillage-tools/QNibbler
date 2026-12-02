package pulse

import (
	"math"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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

func sample(v map[string]*string, at time.Time) Sample {
	smp, err := ParseSample(row(v), at)
	Expect(err).NotTo(HaveOccurred())
	return smp
}

var _ = Describe("Rates between two samples", func() {
	t0 := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	var a, b Sample
	var v map[string]*string
	BeforeEach(func() {
		a = sample(base(), t0)
		v = base()
		v["commits"], v["rollbacks"] = s("1200"), s("14")           // +200 +4 in 2 s
		v["blks_hit"], v["blks_read"] = s("11880"), s("120")        // +1980 hit, +20 read
		v["rows_written"], v["wal_bytes"] = s("2400"), s("3097152") // +400 rows, +2 MiB
		v["deadlocks"] = s("1")
		b = sample(v, t0.Add(2*time.Second))
	})

	It("has no rates at the first point, but does have the current values", func() {
		first := Compute(nil, a)
		Expect(first.Has[Transactions]).To(BeFalse())
		Expect(first.Has[Connections]).To(BeTrue())
		Expect(first.Has[Replication]).To(BeFalse())
		big, _, _ := Show(Transactions, first)
		Expect(big).To(Equal("…"))
	})

	It("computes commits and rollbacks per second", func() {
		Expect(Compute(&a, b).V[Transactions]).To(Equal([2]float64{102, 2}))
	})

	It("computes the cache hit ratio of the interval", func() {
		p := Compute(&a, b)
		Expect(p.V[CacheHit][0]).To(BeNumerically("~", 99.0, 1e-9))
		Expect(p.V[CacheHit][1]).To(BeNumerically("==", 2000))
	})

	It("computes rows written and WAL per second", func() {
		p := Compute(&a, b)
		Expect(p.V[Rows][1]).To(BeNumerically("==", 200))
		Expect(p.V[WALRate][0]).To(BeNumerically("~", 1048576, 1))
		big, _, _ := Show(WALRate, p)
		Expect(big).To(Equal("1.0 MB/s"))
	})

	It("warns about a deadlock", func() {
		_, _, lvl := Show(TempDeadlocks, Compute(&a, b))
		Expect(lvl).To(Equal(Warn))
	})

	It("gives 0, not a negative rate, after a statistics reset", func() {
		v["commits"] = s("5")
		c := sample(v, t0.Add(4*time.Second))
		Expect(Compute(&b, c).V[Transactions][0]).To(BeNumerically(">=", 0))
	})
})

var _ = Describe("Tile levels", func() {
	It("colours connections, locks and the longest query", func() {
		v := base()
		v["conns"], v["waiting_locks"], v["longest_secs"], v["longest_pid"] = s("97"), s("3"), s("4000"), s("4711")
		p := Compute(nil, sample(v, time.Now()))
		for tile, want := range map[int]Level{Connections: Crit, Locks: Warn, Longest: Crit} {
			_, _, lvl := Show(tile, p)
			Expect(lvl).To(Equal(want), "tile %s", Tiles[tile].Title)
		}
		big, detail, _ := Show(Longest, p)
		Expect(big).To(Equal("1 h 06 m"))
		Expect(detail).To(ContainSubstring("4711"))
	})

	Context("on a standby", func() {
		var q Point
		BeforeEach(func() {
			v := base()
			v["standby"], v["wal_bytes"], v["lag_secs"] = s("true"), nil, s("0.4")
			b := sample(v, time.Now())
			q = Compute(&b, b)
		})

		It("shows no WAL of its own", func() {
			big, detail, _ := Show(WALRate, q)
			Expect(big).To(Equal("–"))
			Expect(detail).To(ContainSubstring("standby"))
		})

		It("shows its own delay as the lag", func() {
			big, _, lvl := Show(Replication, q)
			Expect(big).To(Equal("0.4 s"))
			Expect(lvl).To(Equal(Normal))
		})
	})
})

var _ = Describe("History", func() {
	var h *History
	BeforeEach(func() {
		h = &History{Keep: 10 * time.Second}
		t0 := time.Now()
		for i := 0; i < 20; i++ {
			p := Point{At: t0.Add(time.Duration(i) * time.Second)}
			p.V[Connections][0], p.Has[Connections] = float64(i), true
			h.Add(p)
		}
	})

	It("keeps only the points of the chosen time", func() {
		Expect(h.Points).To(HaveLen(11))
		Expect(h.Points[0].V[Connections][0]).To(BeNumerically("==", 9))
	})

	It("gives NaN where there is no value", func() {
		Expect(math.IsNaN(h.Series(Replication, 0)[0])).To(BeTrue())
	})

	It("drops the oldest points when the time gets shorter", func() {
		h.Keep = 5 * time.Second
		h.Trim()
		Expect(h.Points).To(HaveLen(6))
	})
})

var _ = DescribeTable("Number formats",
	func(got, want string) { Expect(got).To(Equal(want)) },
	Entry("a count with separators", Count(1234567), "1,234,567"),
	Entry("a small rate", PerSecond(0.44), "0.4"),
	Entry("a large rate", PerSecond(2500000), "2.5M"),
	Entry("bytes", Bytes(1536), "1.5 kB"),
	Entry("minutes", Duration(75), "1 m 15 s"),
	Entry("hours", Duration(4000), "1 h 06 m"),
)
