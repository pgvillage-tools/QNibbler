package treemap

import (
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Squarify", func() {
	sizes := []float64{6, 6, 4, 3, 2, 2, 1} // the example of the paper
	area := Rect{0, 0, 600, 400}
	var rs []Rect
	BeforeEach(func() { rs = Squarify(sizes, area) })

	It("gives every block its share of the area", func() {
		for i, r := range rs {
			Expect(r.W*r.H).To(BeNumerically("~", sizes[i]/24*area.W*area.H, 0.5), "block %d", i)
		}
	})

	It("keeps every block inside the area", func() {
		for i, r := range rs {
			Expect(r.X).To(BeNumerically(">=", -1e-9), "block %d", i)
			Expect(r.Y).To(BeNumerically(">=", -1e-9), "block %d", i)
			Expect(r.X+r.W).To(BeNumerically("<=", area.W+1e-6), "block %d", i)
			Expect(r.Y+r.H).To(BeNumerically("<=", area.H+1e-6), "block %d", i)
		}
	})

	It("lets no two blocks overlap, and covers the whole area", func() {
		sum := 0.0
		for i, r := range rs {
			sum += r.W * r.H
			for j := 0; j < i; j++ {
				o := rs[j]
				ox := math.Min(r.X+r.W, o.X+o.W) - math.Max(r.X, o.X)
				oy := math.Min(r.Y+r.H, o.Y+o.H) - math.Max(r.Y, o.Y)
				Expect(ox > 1e-6 && oy > 1e-6).To(BeFalse(), "blocks %d and %d overlap: %+v %+v", i, j, r, o)
			}
		}
		Expect(sum).To(BeNumerically("~", area.W*area.H, 1))
	})

	It("makes no block much longer than wide", func() {
		for i, r := range rs {
			Expect(math.Max(r.W/r.H, r.H/r.W)).To(BeNumerically("<=", 3), "block %d", i)
		}
	})

	It("gives nothing for no sizes", func() {
		Expect(Squarify(nil, Rect{0, 0, 10, 10})).To(BeEmpty())
	})

	It("gives a size of 0 no area", func() {
		r := Squarify([]float64{5, 0, 5}, Rect{0, 0, 100, 50})[1]
		Expect(r.W * r.H).To(BeZero())
	})

	It("makes no block without room", func() {
		Expect(Squarify([]float64{1}, Rect{0, 0, 0, 10})[0].W).To(BeZero())
	})

	It("fills the area with a single block", func() {
		Expect(Squarify([]float64{42}, Rect{5, 5, 80, 20})[0]).To(Equal(Rect{5, 5, 80, 20}))
	})
})

func tables() []*Table {
	return []*Table{
		{Schema: "public", Name: "orders", Total: 900, Heap: 600, Index: 250, Live: 100000, Dead: 30000},
		{Schema: "public", Name: "customers", Total: 300, Heap: 200, Index: 100, Live: 5000, Dead: 600},
		{Schema: "public", Name: "log", Total: 50, Live: 10, Dead: 0},
		{Schema: "public", Name: "tiny", Total: 20, Live: 0, Dead: 0},
		{Schema: "sales", Name: "invoices", Total: 500, Live: 20000, Dead: 3000},
		{Schema: "sales", Name: "lines", Total: 40, Live: 1, Dead: 9},
		{Schema: "empty", Name: "nothing", Total: 0},
	}
}

var _ = Describe("Build", func() {
	Context("the largest 3 tables of all schemas", func() {
		var m *Map
		BeforeEach(func() { m = Build(tables(), 3, "") })

		It("counts the tables with a size, the empty ones apart", func() {
			Expect(m.Tables).To(Equal(6))
			Expect(m.Empty).To(Equal(1))
			Expect(m.Bytes).To(BeEquivalentTo(1810))
		})

		It("puts the largest schema first", func() {
			Expect(m.Groups).To(HaveLen(2))
			Expect(m.Groups[0].Schema).To(Equal("public"))
			Expect(m.Groups[1].Schema).To(Equal("sales"))
		})

		It("takes the smaller tables of a schema together in one block", func() {
			pub := m.Groups[0]
			Expect(pub.Tables).To(Equal(4))
			Expect(pub.Blocks).To(HaveLen(3), "orders, customers and the smaller tables")
			Expect(pub.Blocks[2].Table).To(BeNil())
			Expect(pub.Blocks[2].Count).To(Equal(2))
			Expect(pub.Blocks[2].Bytes).To(BeEquivalentTo(70))
			sales := m.Groups[1]
			Expect(sales.Blocks).To(HaveLen(2))
			Expect(sales.Blocks[0].Table.Name).To(Equal("invoices"))
			Expect(sales.Blocks[1].Count).To(Equal(1))
		})
	})

	It("shows only the tables of the schema zoomed into", func() {
		z := Build(tables(), 0, "sales")
		Expect(z.Groups).To(HaveLen(1))
		Expect(z.Groups[0].Blocks).To(HaveLen(2))
		Expect(z.Empty).To(BeZero())
	})

	It("lays out every block inside its schema, under the name strip", func() {
		m := Build(tables(), 0, "")
		m.Layout(Rect{0, 0, 800, 500}, 20, 2)
		for _, g := range m.Groups {
			for _, b := range g.Blocks {
				r := b.Rect
				Expect(r.W).To(BeNumerically(">", 0), "%s has no room", b.Label())
				Expect(r.H).To(BeNumerically(">", 0), "%s has no room", b.Label())
				Expect(r.X).To(BeNumerically(">=", g.Rect.X), b.Label())
				Expect(r.Y).To(BeNumerically(">=", g.Rect.Y+20), b.Label())
				Expect(r.X+r.W).To(BeNumerically("<=", g.Rect.X+g.Rect.W+1e-6), b.Label())
				Expect(r.Y+r.H).To(BeNumerically("<=", g.Rect.Y+g.Rect.H+1e-6), b.Label())
			}
		}
	})
})

var _ = Describe("Colours", func() {
	DescribeTable("by the share of dead rows, as the health report",
		func(name string, want Level) {
			for _, tb := range tables() {
				if tb.Name == name {
					Expect(tb.Level()).To(Equal(want), "%.1f %% dead", tb.DeadPct())
					return
				}
			}
			Fail("no table " + name)
		},
		Entry("23 % dead is red", "orders", Crit),
		Entry("10.7 % dead, but not over 1,000 rows, is green", "customers", Good),
		Entry("no dead rows is green", "log", Good),
		Entry("no statistics is grey", "tiny", Unknown),
		Entry("13 % dead is orange", "invoices", Warn),
		Entry("90 % of 10 rows is still green", "lines", Good),
	)

	It("gives the smaller tables their own colour", func() {
		Expect((&Block{Count: 3}).Level()).To(Equal(Other))
	})
})

var _ = Describe("Words", func() {
	DescribeTable("sizes",
		func(b int64, want string) { Expect(Size(b)).To(Equal(want)) },
		Entry(nil, int64(0), "0 bytes"),
		Entry(nil, int64(812), "812 bytes"),
		Entry(nil, int64(2048), "2.0 kB"),
		Entry(nil, int64(1288490188), "1.2 GB"),
		Entry(nil, int64(300<<20), "300 MB"),
	)

	It("writes row counts with thin separators", func() {
		Expect(Rows(1234567)).To(Equal("1 234 567"))
		Expect(Rows(999)).To(Equal("999"))
	})

	It("sums up the map", func() {
		Expect(Build(tables(), 0, "").Summary("")).To(And(
			ContainSubstring("6 tables"), ContainSubstring("2 schemas"),
			ContainSubstring("1 table with 20 % or more dead rows"), ContainSubstring("1 empty not shown")))
	})

	It("describes the block under the mouse", func() {
		info := Build(tables(), 0, "").Groups[0].Blocks[0].Info()
		Expect(info).To(HavePrefix("public.orders · 900 bytes (table 600 bytes, indexes 250 bytes, TOAST 50 bytes)"))
		Expect(info).To(ContainSubstring("30 000 dead (23.1 %)"))
		Expect(info).To(ContainSubstring("never vacuumed"))
	})
})

var _ = Describe("The schema selector", func() {
	It("lists the schemas largest first, with their red and orange tables", func() {
		ss := Schemas(tables())
		Expect(ss).To(HaveLen(3))
		Expect([]string{ss[0].Name, ss[1].Name, ss[2].Name}).To(Equal([]string{"public", "sales", "empty"}))
		Expect(ss[0].Choice()).To(Equal("public · 1.2 kB · 1 red"))
		Expect(ss[1].Choice()).To(Equal("sales · 540 bytes · 1 orange"))
	})
})

var _ = Describe("The information panel of a table", func() {
	tb := &Table{Schema: "public", Name: "orders", Total: 900, Heap: 600, Index: 250, Live: 100000, Dead: 30000,
		AutoVacuum: "2026-11-30 03:12", AutoVacuums: 4, ManualAnalyze: "2026-12-01 08:40", Analyzes: 1,
		Changed: 1234, SeqScans: 12, IdxScans: 3456789, Inserted: 1, Updated: 2, Deleted: 3}
	got := map[string]string{}
	for _, f := range tb.Fields() {
		got[f.Name] = f.Value
	}

	DescribeTable("shows",
		func(name, want string) { Expect(got).To(HaveKeyWithValue(name, want)) },
		Entry(nil, "Dead rows", "30 000 (23.1 %)"),
		Entry(nil, "Last vacuum", "never"),
		Entry(nil, "Last autovacuum", "2026-11-30 03:12 (4 times in all)"),
		Entry(nil, "Last analyze", "2026-12-01 08:40 (1 time in all)"),
		Entry(nil, "Changed since analyze", "1 234 rows"),
		Entry(nil, "Scans", "12 sequential · 3 456 789 by index"),
	)

	It("says when there are no statistics", func() {
		Expect((&Table{}).Fields()[2].Value).To(Equal("no statistics"))
	})
})

var _ = Describe("Colouring by index share", func() {
	// 8 MB and more is judged; orange from 50 %, red from 75 %
	c := Colour{ByIndex: true, Warn: 50, Crit: 75, MinBytes: 8 << 20}
	const mb = 1 << 20
	tb := func(total, index int64) *Table {
		return &Table{Schema: "public", Name: "t", Total: total * mb, Heap: (total - index) * mb, Index: index * mb, Live: 10}
	}

	DescribeTable("gives the colour of a table",
		func(total, index int64, want Level) { Expect(tb(total, index).LevelBy(c)).To(Equal(want)) },
		Entry("under the warning", int64(100), int64(49), Good),
		Entry("at the warning", int64(100), int64(50), Warn),
		Entry("just under critical", int64(100), int64(74), Warn),
		Entry("at critical", int64(100), int64(75), Crit),
		Entry("small tables stay green", int64(7), int64(6), Good),
		Entry("from the smallest size on", int64(8), int64(7), Crit),
	)

	It("judges every table with a smallest size of 0, and a table without a size not at all", func() {
		c0 := c
		c0.MinBytes = 0
		Expect(tb(1, 1).LevelBy(c0)).To(Equal(Crit))
		Expect((&Table{}).LevelBy(c)).To(Equal(Unknown))
		Expect((&Table{}).IndexPct()).To(Equal(-1.0))
	})

	It("is by dead rows when not by index, as before", func() {
		for _, t := range tables() {
			Expect(t.LevelBy(Colour{})).To(Equal(t.Level()), t.Name)
		}
	})

	It("colours the blocks, counts the red tables in the summary and the selector", func() {
		ts := []*Table{tb(100, 80), tb(200, 120), tb(300, 10)}
		ts[1].Name, ts[2].Name = "u", "v"
		ts[2].Live, ts[2].Dead = 10, 9000 // red by dead rows, green by index
		m := BuildBy(ts, 0, "", c)
		levels := map[string]Level{}
		for _, b := range m.Groups[0].Blocks {
			levels[b.Table.Name] = b.Level()
		}
		Expect(levels).To(Equal(map[string]Level{"t": Crit, "u": Warn, "v": Good}))
		Expect(m.Summary("")).To(ContainSubstring("1 table with 75 % or more of its size in indexes"))
		Expect(m.Summary("")).NotTo(ContainSubstring("dead rows"))
		Expect(SchemasBy(ts, c)[0].Choice()).To(HaveSuffix("· 1 red · 1 orange"))
		Expect(Schemas(ts)[0].Choice()).To(HaveSuffix("· 1 red"), "by dead rows: only v")
	})

	It("adds the share to the line under the mouse only when colouring by it", func() {
		Expect(BuildBy([]*Table{tb(100, 80)}, 0, "", c).Groups[0].Blocks[0].Info()).To(ContainSubstring("indexes 80.0 % of the size"))
		Expect(Build([]*Table{tb(100, 80)}, 0, "").Groups[0].Blocks[0].Info()).NotTo(ContainSubstring("% of the size"))
	})

	It("explains its limits in the legend", func() {
		title, good, warn, crit := c.Legend()
		Expect([]string{title, good, warn, crit}).To(Equal([]string{"Index share:", "under 50 %, or smaller than 8 MB", "50–75 %", "75 % or more"}))
		_, good, _, _ = Colour{ByIndex: true, Warn: 40, Crit: 60}.Legend()
		Expect(good).To(Equal("under 40 %"))
		title, _, _, crit = Colour{}.Legend()
		Expect(title + " " + crit).To(Equal("Dead rows: 20 % or more"))
	})

	It("is in the information panel", func() {
		got := map[string]string{}
		for _, f := range tb(100, 80).Fields() {
			got[f.Name] = f.Value
		}
		Expect(got).To(HaveKeyWithValue("Index share", "80.0 % of the size"))
		Expect((&Table{}).Fields()[3]).To(Equal(Field{"Index share", "no size"}))
	})
})
