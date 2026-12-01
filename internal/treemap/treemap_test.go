package treemap

import (
	"math"
	"strings"
	"testing"
)

func TestSquarifyAreas(t *testing.T) {
	sizes := []float64{6, 6, 4, 3, 2, 2, 1} // the example of the paper
	area := Rect{0, 0, 600, 400}
	rs := Squarify(sizes, area)
	total := 24.0
	sum := 0.0
	for i, r := range rs {
		want := sizes[i] / total * area.W * area.H
		if math.Abs(r.W*r.H-want) > 0.5 {
			t.Errorf("block %d: area %.1f, want %.1f (%+v)", i, r.W*r.H, want, r)
		}
		if r.X < -1e-9 || r.Y < -1e-9 || r.X+r.W > area.W+1e-6 || r.Y+r.H > area.H+1e-6 {
			t.Errorf("block %d outside the area: %+v", i, r)
		}
		sum += r.W * r.H
		for j := 0; j < i; j++ {
			o := rs[j]
			ox := math.Min(r.X+r.W, o.X+o.W) - math.Max(r.X, o.X)
			oy := math.Min(r.Y+r.H, o.Y+o.H) - math.Max(r.Y, o.Y)
			if ox > 1e-6 && oy > 1e-6 {
				t.Errorf("blocks %d and %d overlap: %+v %+v", i, j, r, o)
			}
		}
	}
	if math.Abs(sum-area.W*area.H) > 1 {
		t.Errorf("blocks cover %.1f of %.1f", sum, area.W*area.H)
	}
	// squarified: no block much longer than wide
	for i, r := range rs {
		if a := math.Max(r.W/r.H, r.H/r.W); a > 3 {
			t.Errorf("block %d has aspect ratio %.1f", i, a)
		}
	}
}

func TestSquarifyEdges(t *testing.T) {
	if rs := Squarify(nil, Rect{0, 0, 10, 10}); len(rs) != 0 {
		t.Error("nil sizes")
	}
	rs := Squarify([]float64{5, 0, 5}, Rect{0, 0, 100, 50})
	if rs[1].W*rs[1].H != 0 {
		t.Errorf("a size of 0 gets no area: %+v", rs[1])
	}
	if rs := Squarify([]float64{1}, Rect{0, 0, 0, 10}); rs[0].W != 0 {
		t.Error("no room, no block")
	}
	one := Squarify([]float64{42}, Rect{5, 5, 80, 20})
	if one[0] != (Rect{5, 5, 80, 20}) {
		t.Errorf("one block fills the area: %+v", one[0])
	}
}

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

func TestBuildTopAndOther(t *testing.T) {
	m := Build(tables(), 3, "")
	if m.Tables != 6 || m.Empty != 1 || m.Bytes != 1810 {
		t.Fatalf("tables %d, empty %d, bytes %d", m.Tables, m.Empty, m.Bytes)
	}
	if len(m.Groups) != 2 || m.Groups[0].Schema != "public" || m.Groups[1].Schema != "sales" {
		t.Fatalf("groups: %+v", m.Groups)
	}
	pub := m.Groups[0]
	if len(pub.Blocks) != 3 || pub.Blocks[2].Table != nil || pub.Blocks[2].Count != 2 || pub.Blocks[2].Bytes != 70 {
		t.Errorf("public: orders, customers and one block of 2 smaller tables; got %d blocks", len(pub.Blocks))
	}
	sales := m.Groups[1]
	if len(sales.Blocks) != 2 || sales.Blocks[0].Table.Name != "invoices" || sales.Blocks[1].Count != 1 {
		t.Errorf("sales: invoices and 1 smaller table")
	}
	if pub.Tables != 4 {
		t.Errorf("public has 4 tables, got %d", pub.Tables)
	}
	// zoomed into a schema: only its tables
	z := Build(tables(), 0, "sales")
	if len(z.Groups) != 1 || len(z.Groups[0].Blocks) != 2 || z.Empty != 0 {
		t.Errorf("zoom: %+v", z.Groups)
	}
}

func TestLayoutInGroups(t *testing.T) {
	m := Build(tables(), 0, "")
	m.Layout(Rect{0, 0, 800, 500}, 20, 2)
	for _, g := range m.Groups {
		for _, b := range g.Blocks {
			r := b.Rect
			if r.W <= 0 || r.H <= 0 {
				t.Errorf("%s: no room", b.Label())
			}
			if r.X < g.Rect.X || r.Y < g.Rect.Y+20 || r.X+r.W > g.Rect.X+g.Rect.W+1e-6 || r.Y+r.H > g.Rect.Y+g.Rect.H+1e-6 {
				t.Errorf("%s lies outside its schema: %+v in %+v", b.Label(), r, g.Rect)
			}
		}
	}
}

func TestLevels(t *testing.T) {
	ts := tables()
	want := map[string]Level{"orders": Crit, "customers": Good, "log": Good, "tiny": Unknown, "invoices": Warn, "lines": Good}
	for _, tb := range ts {
		if w, ok := want[tb.Name]; ok && tb.Level() != w {
			t.Errorf("%s: level %d, want %d (%.1f %%)", tb.Name, tb.Level(), w, tb.DeadPct())
		}
	}
	if (&Block{Count: 3}).Level() != Other {
		t.Error("the smaller tables are Other")
	}
}

func TestWords(t *testing.T) {
	for b, want := range map[int64]string{0: "0 bytes", 812: "812 bytes", 2048: "2.0 kB", 1288490188: "1.2 GB", 300 << 20: "300 MB"} {
		if got := Size(b); got != want {
			t.Errorf("Size(%d) = %q, want %q", b, got, want)
		}
	}
	if got := Rows(1234567); got != "1 234 567" {
		t.Errorf("Rows: %q", got)
	}
	if got := Rows(999); got != "999" {
		t.Errorf("Rows: %q", got)
	}
	m := Build(tables(), 0, "")
	s := m.Summary("")
	if !strings.Contains(s, "6 tables") || !strings.Contains(s, "2 schemas") || !strings.Contains(s, "1 table with 20 % or more dead rows") || !strings.Contains(s, "1 empty not shown") {
		t.Errorf("summary: %q", s)
	}
	info := m.Groups[0].Blocks[0].Info()
	if !strings.HasPrefix(info, "public.orders · 900 bytes (table 600 bytes, indexes 250 bytes, TOAST 50 bytes)") || !strings.Contains(info, "30 000 dead (23.1 %)") || !strings.Contains(info, "never vacuumed") {
		t.Errorf("info: %q", info)
	}
}

func TestSchemas(t *testing.T) {
	ss := Schemas(tables())
	if len(ss) != 3 || ss[0].Name != "public" || ss[1].Name != "sales" || ss[2].Name != "empty" {
		t.Fatalf("schemas: %+v", ss)
	}
	if got := ss[0].Choice(); got != "public · 1.2 kB · 1 red" {
		t.Errorf("public: %q", got)
	}
	if got := ss[1].Choice(); got != "sales · 540 bytes · 1 orange" {
		t.Errorf("sales: %q", got)
	}
}

func TestFields(t *testing.T) {
	tb := &Table{Schema: "public", Name: "orders", Total: 900, Heap: 600, Index: 250, Live: 100000, Dead: 30000,
		AutoVacuum: "2026-11-30 03:12", AutoVacuums: 4, ManualAnalyze: "2026-12-01 08:40", Analyzes: 1,
		Changed: 1234, SeqScans: 12, IdxScans: 3456789, Inserted: 1, Updated: 2, Deleted: 3}
	got := map[string]string{}
	for _, f := range tb.Fields() {
		got[f.Name] = f.Value
	}
	for name, want := range map[string]string{
		"Dead rows":             "30 000 (23.1 %)",
		"Last vacuum":           "never",
		"Last autovacuum":       "2026-11-30 03:12 (4 times in all)",
		"Last analyze":          "2026-12-01 08:40 (1 time in all)",
		"Changed since analyze": "1 234 rows",
		"Scans":                 "12 sequential · 3 456 789 by index",
	} {
		if got[name] != want {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
	if (&Table{}).Fields()[2].Value != "no statistics" {
		t.Error("no statistics")
	}
}
