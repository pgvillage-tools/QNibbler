// Package treemap is the Storage treemap: one query lists the user tables of
// the database with their sizes and dead rows; the tables are grouped per
// schema and laid out as blocks whose area is their size ("squarified", so the
// blocks are as square as possible). The colour of a block is its share of
// dead rows, with the thresholds of the health report, or the share of its
// size taken by its indexes, with limits from the settings (see Colour).
package treemap

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"QNibbler/internal/resultset"
)

// SQL lists the user tables (and materialized views) with their sizes.
const SQL = `select s.schemaname as schema, s.relname as name,
       pg_total_relation_size(s.relid) as total_bytes,
       pg_relation_size(s.relid) as table_bytes,
       pg_indexes_size(s.relid) as index_bytes,
       s.n_live_tup as live_rows, s.n_dead_tup as dead_rows,
       coalesce(to_char(greatest(s.last_vacuum, s.last_autovacuum), 'YYYY-MM-DD HH24:MI'), '') as last_vacuum,
       coalesce(to_char(greatest(s.last_analyze, s.last_autoanalyze), 'YYYY-MM-DD HH24:MI'), '') as last_analyze,
       coalesce(to_char(s.last_vacuum, 'YYYY-MM-DD HH24:MI'), '') as manual_vacuum,
       coalesce(to_char(s.last_autovacuum, 'YYYY-MM-DD HH24:MI'), '') as auto_vacuum,
       coalesce(to_char(s.last_analyze, 'YYYY-MM-DD HH24:MI'), '') as manual_analyze,
       coalesce(to_char(s.last_autoanalyze, 'YYYY-MM-DD HH24:MI'), '') as auto_analyze,
       s.vacuum_count, s.autovacuum_count, s.analyze_count, s.autoanalyze_count,
       s.n_mod_since_analyze as changed_since_analyze,
       s.seq_scan, coalesce(s.idx_scan, 0) as idx_scan,
       s.n_tup_ins as inserted, s.n_tup_upd as updated, s.n_tup_del as deleted
from pg_stat_user_tables s
order by 3 desc`

// Table is one table of the treemap.
type Table struct {
	Schema, Name            string
	Total, Heap, Index      int64 // bytes; TOAST is the rest of Total
	Live, Dead              int64
	LastVacuum, LastAnalyze string // the later of manual and auto

	// for the information panel
	ManualVacuum, AutoVacuum, ManualAnalyze, AutoAnalyze string
	Vacuums, AutoVacuums, Analyzes, AutoAnalyzes         int64
	Changed, SeqScans, IdxScans                          int64
	Inserted, Updated, Deleted                           int64
}

// Toast is the size of the TOAST table (long values stored apart).
func (t *Table) Toast() int64 {
	if n := t.Total - t.Heap - t.Index; n > 0 {
		return n
	}
	return 0
}

// FullName is schema.table.
func (t *Table) FullName() string { return t.Schema + "." + t.Name }

// DeadPct is the share of dead rows in %, or -1 when the table has no
// statistics yet (never analyzed, or empty).
func (t *Table) DeadPct() float64 {
	if t.Live+t.Dead == 0 {
		return -1
	}
	return 100 * float64(t.Dead) / float64(t.Live+t.Dead)
}

// IndexPct is the share of the size taken by the indexes in %, or -1 for a
// table without a size.
func (t *Table) IndexPct() float64 {
	if t.Total <= 0 {
		return -1
	}
	return 100 * float64(t.Index) / float64(t.Total)
}

// Level is the colour class of a block.
type Level int

const (
	Unknown Level = iota // no statistics: grey
	Good                 // under 10 % dead rows, or 1,000 dead rows or fewer
	Warn                 // 10–20 %
	Crit                 // 20 % or more: autovacuum is behind (as the health report)
	Other                // the block of the smaller tables of a schema
)

// MinDead: below this number of dead rows a table is always Good, so small
// tables with a few dead rows do not light up (as the health report).
const MinDead = 1000

// Level gives the colour class of a table.
func (t *Table) Level() Level {
	p := t.DeadPct()
	switch {
	case p < 0:
		return Unknown
	case t.Dead <= MinDead || p < 10:
		return Good
	case p < 20:
		return Warn
	}
	return Crit
}

// Colour says what colours the blocks: the share of dead rows (the zero
// value, fixed limits), or the share of the size taken by indexes, with the
// limits of the settings.
type Colour struct {
	ByIndex    bool
	Warn, Crit float64 // index share in %: orange from Warn, red from Crit
	MinBytes   int64   // smaller tables are always green
}

// Default limits of the index share (File › Settings…).
const (
	DefaultIndexWarn  = 50
	DefaultIndexCrit  = 75
	DefaultIndexMinMB = 8
)

// IndexColour is colouring by index share with the default limits.
func IndexColour() Colour {
	return Colour{ByIndex: true, Warn: DefaultIndexWarn, Crit: DefaultIndexCrit, MinBytes: DefaultIndexMinMB << 20}
}

// LevelBy gives the colour class of a table for a colouring.
func (t *Table) LevelBy(c Colour) Level {
	if !c.ByIndex {
		return t.Level()
	}
	p := t.IndexPct()
	switch {
	case p < 0:
		return Unknown
	case t.Total < c.MinBytes || p < c.Warn:
		return Good
	case p < c.Crit:
		return Warn
	}
	return Crit
}

// Legend is the explanation of the colours: the title, then the text of
// Good, Warn and Crit.
func (c Colour) Legend() (title string, good, warn, crit string) {
	if !c.ByIndex {
		return "Dead rows:", "under 10 %", "10–20 %", "20 % or more"
	}
	good = fmt.Sprintf("under %s", pct(c.Warn))
	if c.MinBytes > 0 {
		good += ", or smaller than " + mb(c.MinBytes)
	}
	return "Index share:", good, fmt.Sprintf("%s–%s", trimPct(c.Warn), pct(c.Crit)), pct(c.Crit) + " or more"
}

// redWords is what n red tables have, for the summary above the map.
func (c Colour) redWords(n int) string {
	if !c.ByIndex {
		return "20 % or more dead rows"
	}
	if n == 1 {
		return pct(c.Crit) + " or more of its size in indexes"
	}
	return pct(c.Crit) + " or more of their size in indexes"
}

// mb is a size in whole MB when it is one (8 MB), else as Size.
func mb(b int64) string {
	if b%(1<<20) == 0 {
		return fmt.Sprintf("%d MB", b>>20)
	}
	return Size(b)
}

func pct(f float64) string     { return trimPct(f) + " %" }
func trimPct(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// Parse reads the result of SQL.
func Parse(res *resultset.Result) ([]*Table, error) {
	col := map[string]int{}
	for i, c := range res.Columns {
		col[c] = i
	}
	for _, need := range []string{"schema", "name", "total_bytes"} {
		if _, ok := col[need]; !ok {
			return nil, fmt.Errorf("the storage query did not return a %s column", need)
		}
	}
	var out []*Table
	for r := range res.Rows {
		get := func(c string) string {
			if i, ok := col[c]; ok && !res.IsNull(r, i) {
				return res.Cell(r, i)
			}
			return ""
		}
		num := func(c string) int64 {
			n, _ := strconv.ParseFloat(strings.TrimSpace(get(c)), 64)
			return int64(n)
		}
		out = append(out, &Table{Schema: get("schema"), Name: get("name"),
			Total: num("total_bytes"), Heap: num("table_bytes"), Index: num("index_bytes"),
			Live: num("live_rows"), Dead: num("dead_rows"),
			LastVacuum: get("last_vacuum"), LastAnalyze: get("last_analyze"),
			ManualVacuum: get("manual_vacuum"), AutoVacuum: get("auto_vacuum"),
			ManualAnalyze: get("manual_analyze"), AutoAnalyze: get("auto_analyze"),
			Vacuums: num("vacuum_count"), AutoVacuums: num("autovacuum_count"),
			Analyzes: num("analyze_count"), AutoAnalyzes: num("autoanalyze_count"),
			Changed: num("changed_since_analyze"), SeqScans: num("seq_scan"), IdxScans: num("idx_scan"),
			Inserted: num("inserted"), Updated: num("updated"), Deleted: num("deleted")})
	}
	return out, nil
}

// Block is one block of the map: a table, or the smaller tables of a schema
// taken together.
type Block struct {
	Table *Table // nil for the "other" block
	Count int    // the number of tables in an "other" block
	Bytes int64
	Rect  Rect
	By    Colour // what colours the block
}

// Label is the text in a block.
func (b *Block) Label() string {
	if b.Table == nil {
		return fmt.Sprintf("%d smaller tables", b.Count)
	}
	return b.Table.Name
}

// Level is the colour class of the block.
func (b *Block) Level() Level {
	if b.Table == nil {
		return Other
	}
	return b.Table.LevelBy(b.By)
}

// Group is a schema with its blocks.
type Group struct {
	Schema string
	Bytes  int64
	Tables int // all tables of the schema, shown or not
	Rect   Rect
	Blocks []*Block
}

// Map is a laid-out treemap.
type Map struct {
	Groups []*Group
	Bytes  int64 // all tables shown, the smaller ones included
	Tables int   // tables with a size
	Empty  int   // tables of 0 bytes: not on the map
	By     Colour
}

// BuildBy is Build with a colouring.
func BuildBy(tables []*Table, top int, schema string, c Colour) *Map {
	m := Build(tables, top, schema)
	m.By = c
	for _, g := range m.Groups {
		for _, b := range g.Blocks {
			b.By = c
		}
	}
	return m
}

// Build groups the tables per schema, keeps the top largest tables (in the
// schema, when schema is set; otherwise over all schemas) and takes the rest of
// each schema together in one block. It does not lay the map out yet.
func Build(tables []*Table, top int, schema string) *Map {
	m := &Map{}
	var keep []*Table
	for _, t := range tables {
		if schema != "" && t.Schema != schema {
			continue
		}
		if t.Total <= 0 {
			m.Empty++
			continue
		}
		keep = append(keep, t)
	}
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].Total > keep[j].Total })
	m.Tables = len(keep)
	groups := map[string]*Group{}
	var order []*Group
	for i, t := range keep {
		g := groups[t.Schema]
		if g == nil {
			g = &Group{Schema: t.Schema}
			groups[t.Schema] = g
			order = append(order, g)
		}
		g.Bytes += t.Total
		g.Tables++
		m.Bytes += t.Total
		if top <= 0 || i < top {
			g.Blocks = append(g.Blocks, &Block{Table: t, Bytes: t.Total})
			continue
		}
		var other *Block
		if n := len(g.Blocks); n > 0 && g.Blocks[n-1].Table == nil {
			other = g.Blocks[n-1]
		} else {
			other = &Block{}
			g.Blocks = append(g.Blocks, other)
		}
		other.Count++
		other.Bytes += t.Total
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].Bytes > order[j].Bytes })
	for _, g := range order {
		// the "other" block can be larger than the smallest table shown: sort by size
		sort.SliceStable(g.Blocks, func(i, j int) bool { return g.Blocks[i].Bytes > g.Blocks[j].Bytes })
	}
	m.Groups = order
	return m
}

// Rect is a rectangle in pixels.
type Rect struct{ X, Y, W, H float64 }

// Inset is the rectangle made smaller by d on every side (never below 0).
func (r Rect) Inset(d float64) Rect {
	out := Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d}
	if out.W < 0 {
		out.W = 0
	}
	if out.H < 0 {
		out.H = 0
	}
	return out
}

// Contains reports whether the point lies in the rectangle.
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Layout lays out the groups in area and the blocks in their group. A group
// gets a header strip of head pixels for its name when it is tall enough, and
// gap pixels of space around its blocks.
func (m *Map) Layout(area Rect, head, gap float64) {
	sizes := make([]float64, len(m.Groups))
	for i, g := range m.Groups {
		sizes[i] = float64(g.Bytes)
	}
	for i, r := range Squarify(sizes, area) {
		g := m.Groups[i]
		g.Rect = r
		inner := r.Inset(gap)
		if inner.H > 3*head {
			inner.Y += head
			inner.H -= head
		}
		bs := make([]float64, len(g.Blocks))
		for j, b := range g.Blocks {
			bs[j] = float64(b.Bytes)
		}
		for j, br := range Squarify(bs, inner) {
			g.Blocks[j].Rect = br
		}
	}
}

// Squarify lays out sizes (largest first works best) in area, each rectangle
// with an area in proportion to its size, as square as possible (Bruls,
// Huizing and van Wijk, 2000). The result is in the order of sizes.
func Squarify(sizes []float64, area Rect) []Rect {
	out := make([]Rect, len(sizes))
	total := 0.0
	for _, s := range sizes {
		if s > 0 {
			total += s
		}
	}
	if total == 0 || area.W <= 0 || area.H <= 0 {
		return out
	}
	scale := area.W * area.H / total
	idx := make([]int, 0, len(sizes))
	for i, s := range sizes {
		if s > 0 {
			idx = append(idx, i)
		}
	}
	free := area
	for len(idx) > 0 {
		short := math.Min(free.W, free.H)
		row := []int{idx[0]}
		rowSum := sizes[idx[0]] * scale
		n := 1
		for n < len(idx) {
			next := sizes[idx[n]] * scale
			if worst(row, rowSum, short, sizes, scale) < worstWith(row, rowSum+next, short, sizes, scale, next) {
				break
			}
			row = append(row, idx[n])
			rowSum += next
			n++
		}
		idx = idx[n:]
		// place the row along the short side
		if free.W >= free.H { // a column on the left
			w := rowSum / free.H
			if len(idx) == 0 {
				w = free.W
			}
			y := free.Y
			for k, i := range row {
				h := sizes[i] * scale / w
				if k == len(row)-1 {
					h = free.Y + free.H - y
				}
				out[i] = Rect{free.X, y, w, h}
				y += h
			}
			free.X += w
			free.W -= w
		} else { // a row on top
			h := rowSum / free.W
			if len(idx) == 0 {
				h = free.H
			}
			x := free.X
			for k, i := range row {
				w := sizes[i] * scale / h
				if k == len(row)-1 {
					w = free.X + free.W - x
				}
				out[i] = Rect{x, free.Y, w, h}
				x += w
			}
			free.Y += h
			free.H -= h
		}
		if free.W < 0 {
			free.W = 0
		}
		if free.H < 0 {
			free.H = 0
		}
	}
	return out
}

// worst is the worst aspect ratio of a row with total area sum along side.
func worst(row []int, sum, side float64, sizes []float64, scale float64) float64 {
	lo, hi := math.Inf(1), 0.0
	for _, i := range row {
		a := sizes[i] * scale
		lo = math.Min(lo, a)
		hi = math.Max(hi, a)
	}
	return ratio(lo, hi, sum, side)
}

func worstWith(row []int, sum, side float64, sizes []float64, scale float64, extra float64) float64 {
	lo, hi := extra, extra
	for _, i := range row {
		a := sizes[i] * scale
		lo = math.Min(lo, a)
		hi = math.Max(hi, a)
	}
	return ratio(lo, hi, sum, side)
}

func ratio(lo, hi, sum, side float64) float64 {
	s2, w2 := sum*sum, side*side
	return math.Max(w2*hi/s2, s2/(w2*lo))
}

// Size gives bytes in human units: 812 kB, 1.2 GB.
func Size(b int64) string {
	units := []string{"bytes", "kB", "MB", "GB", "TB", "PB"}
	f := float64(b)
	u := 0
	for f >= 1024 && u < len(units)-1 {
		f /= 1024
		u++
	}
	switch {
	case u == 0:
		return fmt.Sprintf("%d bytes", b)
	case f >= 100:
		return fmt.Sprintf("%.0f %s", f, units[u])
	}
	return fmt.Sprintf("%.1f %s", f, units[u])
}

// Rows gives a row count with thin separators: 1 234 567.
func Rows(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// Info is the line under the map for a block under the mouse.
func (b *Block) Info() string {
	if b.Table == nil {
		return fmt.Sprintf("%d smaller tables · %s together · click to see the schema in full", b.Count, Size(b.Bytes))
	}
	t := b.Table
	parts := []string{
		t.FullName(),
		fmt.Sprintf("%s (table %s, indexes %s, TOAST %s)", Size(t.Total), Size(t.Heap), Size(t.Index), Size(t.Toast())),
	}
	if b.By.ByIndex {
		parts = append(parts, fmt.Sprintf("indexes %.1f %% of the size", t.IndexPct()))
	}
	parts = append(parts, Rows(t.Live)+" rows")
	if p := t.DeadPct(); p >= 0 {
		parts = append(parts, fmt.Sprintf("%s dead (%.1f %%)", Rows(t.Dead), p))
	} else {
		parts = append(parts, "no statistics yet")
	}
	if t.LastVacuum != "" {
		parts = append(parts, "last vacuum "+t.LastVacuum)
	} else {
		parts = append(parts, "never vacuumed")
	}
	return strings.Join(parts, " · ")
}

// Summary is the line above the map.
func (m *Map) Summary(schema string) string {
	where := fmt.Sprintf("%d schemas", len(m.Groups))
	if len(m.Groups) == 1 {
		where = "1 schema"
	}
	if schema != "" {
		where = "schema " + schema
	}
	s := fmt.Sprintf("%s in %d tables · %s", Size(m.Bytes), m.Tables, where)
	n := 0
	for _, g := range m.Groups {
		for _, b := range g.Blocks {
			if b.Level() == Crit {
				n++
			}
		}
	}
	switch {
	case n == 1:
		s += " · 1 table with " + m.By.redWords(1)
	case n > 1:
		s += fmt.Sprintf(" · %d tables with %s", n, m.By.redWords(n))
	}
	if m.Empty > 0 {
		s += fmt.Sprintf(" · %d empty not shown", m.Empty)
	}
	return s
}

// Schema is a schema in the schema selector: its size and how many of its
// tables are orange or red.
type Schema struct {
	Name               string
	Bytes              int64
	Tables, Warn, Crit int
}

// Choice is the text of the schema in the selector: "public · 2.1 MB · 1 red".
func (s Schema) Choice() string {
	out := s.Name + " · " + Size(s.Bytes)
	if s.Crit > 0 {
		out += fmt.Sprintf(" · %d red", s.Crit)
	}
	if s.Warn > 0 {
		out += fmt.Sprintf(" · %d orange", s.Warn)
	}
	return out
}

// Schemas lists the schemas of the tables, largest first, counting the
// orange and red tables by dead rows.
func Schemas(tables []*Table) []Schema { return SchemasBy(tables, Colour{}) }

// SchemasBy lists the schemas, counting the orange and red tables of a colouring.
func SchemasBy(tables []*Table, c Colour) []Schema {
	idx := map[string]int{}
	var out []Schema
	for _, t := range tables {
		i, ok := idx[t.Schema]
		if !ok {
			i = len(out)
			idx[t.Schema] = i
			out = append(out, Schema{Name: t.Schema})
		}
		s := &out[i]
		s.Bytes += t.Total
		s.Tables++
		switch t.LevelBy(c) {
		case Warn:
			s.Warn++
		case Crit:
			s.Crit++
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes > out[j].Bytes
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Field is one line of the information panel of a table.
type Field struct{ Name, Value string }

// Fields are the details of a table for its information panel.
func (t *Table) Fields() []Field {
	when := func(at string, n int64) string {
		if at == "" {
			return "never"
		}
		return fmt.Sprintf("%s (%s in all)", at, plural(n, "time"))
	}
	dead := "no statistics"
	if p := t.DeadPct(); p >= 0 {
		dead = fmt.Sprintf("%s (%.1f %%)", Rows(t.Dead), p)
	}
	index := "no size"
	if p := t.IndexPct(); p >= 0 {
		index = fmt.Sprintf("%.1f %% of the size", p)
	}
	return []Field{
		{"Size", fmt.Sprintf("%s: table %s, indexes %s, TOAST %s", Size(t.Total), Size(t.Heap), Size(t.Index), Size(t.Toast()))},
		{"Rows", Rows(t.Live)},
		{"Dead rows", dead},
		{"Index share", index},
		{"Changed since analyze", Rows(t.Changed) + " rows"},
		{"Last vacuum", when(t.ManualVacuum, t.Vacuums)},
		{"Last autovacuum", when(t.AutoVacuum, t.AutoVacuums)},
		{"Last analyze", when(t.ManualAnalyze, t.Analyzes)},
		{"Last autoanalyze", when(t.AutoAnalyze, t.AutoAnalyzes)},
		{"Scans", fmt.Sprintf("%s sequential · %s by index", Rows(t.SeqScans), Rows(t.IdxScans))},
		{"Rows written", fmt.Sprintf("%s inserted · %s updated · %s deleted", Rows(t.Inserted), Rows(t.Updated), Rows(t.Deleted))},
	}
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return Rows(n) + " " + word + "s"
}
