package report

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	g "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/chart"
	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
)

// Ginkgo is imported as g in this package: its Report type would clash with ours.

func sp(s string) *string  { return &s }
func f(v float64) *float64 { return &v }
func s(v string) *string   { return &v }

// fakeDB answers every check with a canned result chosen by a substring of the SQL.
type fakeDB struct{ calls int }

func (f *fakeDB) Run(_ context.Context, sql string, _ int) (*resultset.Result, error) {
	f.calls++
	r := &resultset.Result{Duration: time.Millisecond}
	switch {
	case strings.Contains(sql, "server_version_num"):
		r.Columns = []string{"n", "v"}
		r.AddRow([]*string{sp("170002"), sp("17.2")})
	case strings.Contains(sql, "blks_hit"):
		r.Columns = []string{"database", "cache_hit_pct"}
		r.AddRow([]*string{sp("app"), sp("99.80")})
		r.AddRow([]*string{sp("<script>alert(1)</script>"), sp("85.10")})
	case strings.Contains(sql, "pg_hba_file_rules"):
		return nil, errors.New("ERROR: permission denied for view pg_hba_file_rules (SQLSTATE 42501)")
	case strings.Contains(sql, "pg_stat_archiver"):
		return nil, errors.New("ERROR: something broke (SQLSTATE XX000)")
	case strings.Contains(sql, "'(unknown)') as state"):
		r.Columns = []string{"state", "sessions"}
		r.AddRow([]*string{sp("active"), sp("3")})
		r.AddRow([]*string{sp("idle"), sp("12")})
		r.AddRow([]*string{nil, sp("5")})
	default:
		r.Columns = []string{"x"}
	}
	return r, nil
}

// builtinLook looks numbers up in the built-in library only.
func builtinLook() Lookup { return Libraries(nil, querylib.Starter()) }

func healthDef() *Definition { return Build(Templates()[0], builtinLook()) }

var _ = g.Describe("The built-in reports", func() {
	g.It("are the Health report (7 chapters, 31 queries) and the Quick check (3 chapters, 10 queries)", func() {
		t := Templates()
		Expect(t).To(HaveLen(2))
		Expect(t[0].Title).To(Equal("Health report"))
		Expect(t[0].Chapters).To(HaveLen(7))
		Expect(t[0].QueryCount()).To(Equal(31))
		Expect(t[1].Title).To(Equal("Quick check"))
		Expect(t[1].Chapters).To(HaveLen(3))
		Expect(t[1].QueryCount()).To(Equal(10))
		for _, sp := range t {
			Expect(sp.Builtin).To(BeTrue())
		}
	})

	g.It("only name queries of the built-in library that can run in a report", func() {
		for _, sp := range Templates() {
			d := Build(sp, builtinLook())
			for _, grp := range d.Groups {
				for _, c := range grp.Checks {
					Expect(c.Problem).To(BeEmpty(), "%s / %s / %s", sp.Title, grp.Title, c.Title)
					Expect(c.Query).NotTo(BeNil())
				}
			}
		}
	})

	g.It("give fresh copies, so changing one does not change the next", func() {
		Templates()[0].Chapters[0].Title = "changed"
		Expect(Templates()[0].Chapters[0].Title).To(Equal("Database information"))
	})

	g.It("name queries to look further, at least 5 of them, with their tree path", func() {
		n := 0
		for _, grp := range healthDef().Groups {
			for _, c := range grp.Checks {
				if c.See != "" {
					n++
					Expect(c.SeeQuery).NotTo(BeNil())
					Expect(querylib.Starter().Find(c.See)).NotTo(BeNil(), "check %q: see %q", c.Title, c.See)
				}
			}
		}
		Expect(n).To(BeNumerically(">=", 5))
	})
})

var _ = g.Describe("Evaluate", func() {
	var r *resultset.Result
	g.BeforeEach(func() {
		r = &resultset.Result{Columns: []string{"db", "pct"}}
		r.AddRow([]*string{sp("a"), sp("99.5")})
		r.AddRow([]*string{sp("b"), sp("80")})
		r.AddRow([]*string{sp("c"), nil})
	})

	g.It("gives the worst status, and says why", func() {
		st, why := Evaluate(&Rule{Col: 1, WarnBelow: f(99), CritBelow: f(90)}, r)
		Expect(st).To(Equal(Crit))
		Expect(why).To(ContainSubstring("b: pct = 80"))
	})

	g.It("is OK when no value crosses the threshold", func() {
		st, _ := Evaluate(&Rule{Col: 1, WarnBelow: f(50)}, r)
		Expect(st).To(Equal(OK))
	})

	g.It("compares text in any case", func() {
		st, _ := Evaluate(&Rule{Col: 0, WarnEquals: s("B")}, r)
		Expect(st).To(Equal(Warn))
	})

	g.It("warns when there are rows, or more rows than allowed", func() {
		st, _ := Evaluate(&Rule{WarnIfRows: true}, r)
		Expect(st).To(Equal(Warn))
		st, _ = Evaluate(&Rule{WarnIfRows: true}, &resultset.Result{Columns: []string{"x"}})
		Expect(st).To(Equal(OK), "no rows is OK")
		two := 2
		st, _ = Evaluate(&Rule{WarnAboveRows: &two}, r)
		Expect(st).To(Equal(Warn))
	})

	g.It("gives an error for a column that is not there", func() {
		st, _ := Evaluate(&Rule{Col: 7, WarnAbove: f(1)}, r)
		Expect(st).To(Equal(Error))
	})

	g.It("matches t/f in a rule with true/false in the result", func() {
		b := &resultset.Result{Columns: []string{"slot", "active"}}
		b.AddRow([]*string{sp("old"), sp("false")})
		st, _ := Evaluate(&Rule{Col: 1, WarnEquals: s("f")}, b)
		Expect(st).To(Equal(Warn))
		st, _ = Evaluate(&Rule{Col: 1, WarnEquals: s("true")}, b)
		Expect(st).To(Equal(OK), "false is not true")
	})

	g.It("gives Info without a rule", func() {
		st, _ := Evaluate(nil, r)
		Expect(st).To(Equal(Info))
	})
})

var _ = g.Describe("A health report", func() {
	var rep *Report
	var steps int
	g.BeforeEach(func() {
		steps = 0
		rep = Run(context.Background(), &fakeDB{}, healthDef(),
			Meta{Connection: "host='x' password=********", ReporterVersion: "2.0.0"},
			func(done, total int, title string) { steps++ })
	})

	g.It("knows the server version", func() {
		Expect(rep.ServerVersion).To(Equal("17.2"))
		Expect(rep.VersionNum).To(Equal(170002))
	})

	g.It("counts critical, skipped and failed checks", func() {
		Expect(rep.Count(Crit)).To(BeNumerically(">=", 1))
		Expect(rep.Count(Skipped)).To(Equal(1), "the check without permission")
		Expect(rep.Count(Error)).To(Equal(1), "the check that broke")
		Expect(rep.Overall()).To(Equal(Crit))
	})

	g.It("lists the findings, critical first", func() {
		fs := rep.Findings()
		Expect(fs).NotTo(BeEmpty())
		Expect(fs[0].Status).To(Equal(Crit))
	})

	g.It("reports progress for every check and the version query", func() {
		Expect(steps).To(Equal(healthDef().CheckCount() + 1))
	})

	g.It("writes HTML with charts, escaped database values and the filter", func() {
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		out := b.String()
		for _, want := range []string{"<svg", "Health summary", "&lt;script&gt;alert(1)&lt;/script&gt;", "PostgreSQL 17.2",
			"not allowed for this user", "class=\"null\"", "Show only findings"} {
			Expect(out).To(ContainSubstring(want))
		}
		Expect(out).NotTo(ContainSubstring("<script>alert(1)"), "a database value must be escaped")
	})

	g.It("carries the Nibble logo inside, so it fetches nothing from the internet", func() {
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		out := b.String()
		Expect(out).To(ContainSubstring(`<img src="data:image/png;base64,`))
		Expect(out).NotTo(MatchRegexp(`src="https?://`), "no image or script from the internet")
		Expect(out).To(ContainSubstring(`<a href="https://www.nibble-it.nl">`), "the logo still links to the website")
		Expect(logoPNG[:8]).To(Equal([]byte("\x89PNG\r\n\x1a\n")), "the built-in logo is a PNG")
	})

	g.It("writes the file (and a copy to look at with QNIBBLE_SAMPLE=path)", func() {
		Expect(WriteFile(filepath.Join(g.GinkgoT().TempDir(), "r.html"), rep)).To(Succeed())
		if out := os.Getenv("QNIBBLE_SAMPLE"); out != "" {
			Expect(WriteFile(out, rep)).To(Succeed())
		}
	})
})

var _ = g.Describe("A cancelled report", func() {
	g.It("skips the rest of the checks", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		db := &fakeDB{}
		rep := Run(ctx, db, healthDef(), Meta{}, nil)
		Expect(db.calls).To(Equal(1))
		Expect(rep.Count(Skipped)).To(Equal(healthDef().CheckCount()))
	})
})

// lib is a small own library: 1001 plain, 1002 with a chart and a rule,
// 1003 with a {name} parameter, 1004 looks further at 1001.
func ownLib() *querylib.Library {
	l, err := querylib.Parse([]byte(`{"next_id": 1005, "queries": [{"name": "Mine", "children": [
		{"name": "Plain", "query_id": 1001, "sql": "select 1 as x", "description": "says one"},
		{"name": "Charted", "query_id": 1002, "sql": "select 'a' as l, 5 as v", "graph": "line", "labelcol": 0, "valcol": 1, "color": "green",
		 "status": {"column": "v", "warn_above": 3}},
		{"name": "Detail", "query_id": 1003, "sql": "select * from pg_class where relname = {relname}"},
		{"name": "Further", "query_id": 1004, "sql": "select 2", "see": 1001}]}]}`), "test")
	Expect(err).NotTo(HaveOccurred())
	return l
}

var _ = g.Describe("Building a report", func() {
	var look Lookup
	g.BeforeEach(func() { look = Libraries(ownLib(), querylib.Starter()) })

	build := func(entries ...*Entry) []Check {
		d := Build(&Spec{Title: "T", Subtitle: "S", Intro: "I", Chapters: []*Chapter{{Title: "One", Intro: "first", Queries: entries}}}, look)
		Expect(d.Title).To(Equal("T"))
		Expect(d.Subtitle).To(Equal("S"))
		Expect(d.Intro).To(Equal("I"))
		Expect(d.Groups[0].Intro).To(Equal("first"))
		return d.Groups[0].Checks
	}

	g.It("takes name, explanation, SQL, chart and rule from the query", func() {
		c := build(&Entry{Query: 1002})[0]
		Expect(c.Title).To(Equal("Charted"))
		Expect(c.SQL).To(Equal("select 'a' as l, 5 as v"))
		Expect(c.Chart).To(Equal(&ChartSpec{Type: "line", Label: 0, Value: 1, Color: "green"}))
		Expect(c.Rule.Column).To(Equal("v"))
		Expect(c.Show).To(Equal(ShowBoth), "a query with a chart shows both by default")
		Expect(build(&Entry{Query: 1001})[0].Show).To(Equal(ShowTable))
	})

	g.It("uses the title, show, rows and status of the entry", func() {
		three := 3.0
		c := build(&Entry{Query: 1002, Title: " Mine now ", Show: ShowChart, Rows: 5, Status: &Rule{Column: "v", CritAbove: &three}})[0]
		Expect(c.Title).To(Equal("Mine now"))
		Expect(c.Show).To(Equal(ShowChart))
		Expect(c.Rows).To(Equal(5))
		Expect(c.Rule.CritAbove).NotTo(BeNil())
		Expect(c.ShowsChart()).To(BeTrue())
		Expect(c.ShowsTable()).To(BeFalse())
	})

	g.It("shows the table when only the chart is asked but the query has none", func() {
		c := build(&Entry{Query: 1001, Show: ShowChart})[0]
		Expect(c.ShowsTable()).To(BeTrue())
		Expect(c.ShowsChart()).To(BeFalse())
	})

	g.It("finds own queries first, then built-in ones, with the path of the tree", func() {
		cs := build(&Entry{Query: 1004}, &Entry{Query: 10})
		Expect(cs[0].See).To(Equal("Mine / Plain"))
		Expect(cs[1].Title).To(Equal("Blocked sessions"))
		_, path := look(10)
		Expect(path).To(Equal("Built-in / Activity / Blocked sessions"))
	})

	g.It("has no Built-in prefix when the own library is the built-in one", func() {
		lib := querylib.Starter()
		_, path := Libraries(lib, lib)(10)
		Expect(path).To(Equal("Activity / Blocked sessions"))
	})

	g.It("marks a removed query and a query with parameters as problems", func() {
		cs := build(&Entry{Query: 1999}, &Entry{Query: 1999, Title: "Was here"}, &Entry{Query: 1003})
		Expect(cs[0].Problem).To(Equal(ProblemRemoved))
		Expect(cs[0].Title).To(Equal("Removed query"))
		Expect(cs[1].Title).To(Equal("Was here"))
		Expect(cs[2].Problem).To(Equal(ProblemParams))
	})

	g.It("gives chapters with the same name their own ID", func() {
		d := Build(&Spec{Title: "T", Chapters: []*Chapter{{Title: "My Chapter!"}, {Title: "my chapter"}, {Title: "!!"}}}, look)
		Expect(d.Groups[0].ID).To(Equal("my_chapter"))
		Expect(d.Groups[1].ID).To(Equal("my_chapter_"))
		Expect(d.Groups[2].ID).To(Equal("chapter"))
	})
})

// rowsDB gives 30 rows of a label and a growing value.
type rowsDB struct{}

func (rowsDB) Run(_ context.Context, sql string, _ int) (*resultset.Result, error) {
	r := &resultset.Result{Columns: []string{"l", "v"}}
	if strings.Contains(sql, "server_version_num") {
		r.AddRow([]*string{sp("160001"), sp("16.1")})
		return r, nil
	}
	for i := 1; i <= 30; i++ {
		r.AddRow([]*string{sp(strings.Repeat("x", i%5+1)), sp(strconv.Itoa(i))})
	}
	return r, nil
}

var _ = g.Describe("Running a built report", func() {
	look := func() Lookup { return Libraries(ownLib(), querylib.Starter()) }
	run := func(e ...*Entry) *Report {
		d := Build(&Spec{Title: "Mine", Subtitle: "Sub <b>", Chapters: []*Chapter{{Title: "C", Intro: "Chapter intro", Queries: e}}}, look())
		return Run(context.Background(), rowsDB{}, d, Meta{}, nil)
	}

	g.It("shows at most the rows asked, but rates all of them", func() {
		rep := run(&Entry{Query: 1002, Rows: 4, Status: &Rule{Column: "v", WarnAbove: f(29)}})
		c := rep.Groups[0].Checks[0]
		Expect(c.Result.Rows).To(HaveLen(30))
		Expect(c.Shown.Rows).To(HaveLen(4))
		Expect(c.Shown.Truncated()).To(BeTrue())
		Expect(c.Status).To(Equal(Warn), "row 30 is above 29, even though only 4 rows are shown")
	})

	g.It("does not run a problem entry, and fails it with the problem", func() {
		rep := run(&Entry{Query: 1999}, &Entry{Query: 1003})
		Expect(rep.Groups[0].Checks[0].Status).To(Equal(Error))
		Expect(rep.Groups[0].Checks[0].Reason).To(Equal(ProblemRemoved))
		Expect(rep.Groups[0].Checks[1].Reason).To(Equal(ProblemParams))
	})

	g.It("writes subtitle, introductions, the line chart in its colour, and leaves out what is not asked", func() {
		rep := run(&Entry{Query: 1002, Show: ShowChart}, &Entry{Query: 1001, Show: ShowTable}, &Entry{Query: 1004, Title: "Look"})
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		out := b.String()
		Expect(out).To(ContainSubstring(`<p class="subtitle">Sub &lt;b&gt;</p>`))
		Expect(out).To(ContainSubstring("Chapter intro"))
		Expect(out).To(ContainSubstring("<polyline"))
		Expect(out).To(ContainSubstring(chart.Hex(chart.ColorByName("green"))))
		Expect(strings.Count(out, "<table>")).To(Equal(2), "the chart-only entry has no table")
	})

	g.It("says where to look further on a warning", func() {
		d := Build(&Spec{Title: "T", Chapters: []*Chapter{{Title: "C", Queries: []*Entry{{Query: 1004, Status: &Rule{WarnIfRows: true}}}}}}, look())
		rep := Run(context.Background(), rowsDB{}, d, Meta{}, nil)
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		Expect(b.String()).To(ContainSubstring("Look further: Mine / Plain"))
	})

	g.It("says 'For information' when nothing has a status rule", func() {
		rep := run(&Entry{Query: 1001}, &Entry{Query: 1002, Status: &Rule{}})
		Expect(rep.Unrated()).To(BeTrue(), "an empty own rule is no rule")
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		Expect(b.String()).To(ContainSubstring("For information"))
		Expect(b.String()).To(ContainSubstring("2 queries, none with a status rule"))
		Expect(b.String()).NotTo(ContainSubstring("All checks passed"))
	})

	g.It("counts one warning as 1 warning", func() {
		rep := run(&Entry{Query: 1002}) // v = 1..30, warn above 3
		Expect(rep.Unrated()).To(BeFalse())
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		Expect(b.String()).To(ContainSubstring("0 critical, 1 warning, 0 failed"))
	})

	g.It("draws a heatmap", func() {
		lib, err := querylib.Parse([]byte(`{"next_id": 1002, "queries": [{"name": "Heat", "query_id": 1001, "sql": "select 1", "graph": "heatmap", "labelcol": 0, "colcol": 1, "valcol": 2}]}`), "t")
		Expect(err).NotTo(HaveOccurred())
		d := Build(&Spec{Title: "T", Chapters: []*Chapter{{Title: "C", Queries: []*Entry{{Query: 1001}}}}}, Libraries(lib, nil))
		rep := Run(context.Background(), heatDB{}, d, Meta{}, nil)
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		Expect(b.String()).To(ContainSubstring("by row (rows) and day (columns)"))
		Expect(b.String()).To(ContainSubstring("heat-empty"), "one cell has no value")
	})

	g.It("draws a heatmap in the wide form: every number column a column, in the order of the query", func() {
		lib, err := querylib.Parse([]byte(`{"next_id": 1002, "queries": [{"name": "Wide", "query_id": 1001, "sql": "select wide", "graph": "heatmap", "heat_layout": "wide", "labelcol": 0}]}`), "t")
		Expect(err).NotTo(HaveOccurred())
		d := Build(&Spec{Title: "T", Chapters: []*Chapter{{Title: "C", Queries: []*Entry{{Query: 1001}}}}}, Libraries(lib, nil))
		rep := Run(context.Background(), wideDB{}, d, Meta{}, nil)
		var b bytes.Buffer
		Expect(rep.WriteHTML(&b)).To(Succeed())
		html := b.String()
		Expect(html).To(ContainSubstring("values by database (rows) and the number columns"))
		Expect(strings.Index(html, ">active</text>")).To(BeNumerically("<", strings.Index(html, ">idle</text>")))
		Expect(html).NotTo(ContainSubstring(">note</text>"), "a text column is no heatmap column")
	})

	g.It("carries the wide form along in a .qnr report file", func() {
		lib, err := querylib.Parse([]byte(`{"next_id": 1002, "queries": [{"name": "Wide", "query_id": 1001, "sql": "select wide", "graph": "heatmap", "heat_layout": "wide", "labelcol": 0}]}`), "t")
		Expect(err).NotTo(HaveOccurred())
		spec := &Spec{Title: "T", Chapters: []*Chapter{{Title: "C", Queries: []*Entry{{Query: 1001}}}}}
		bundle, _ := Export(spec, Libraries(lib, nil), "test", time.Now())
		Expect(bundle.Queries[0].HeatLayout).To(Equal("wide"))
		n, _ := bundle.Lookup()(bundle.Report.Chapters[0].Queries[0].Query)
		Expect(n).NotTo(BeNil())
		Expect(n.WideHeat()).To(BeTrue())
	})

	g.It("gives a heatmap a legend: the lowest and highest value and an empty cell", func() {
		h, err := chart.BuildHeat([]string{"a", "a", "b"}, []string{"Mon", "Tue", "Mon"}, []float64{1, 5, 3})
		Expect(err).NotTo(HaveOccurred())
		svg := HeatSVG(h, "value", "row", "day", "")
		Expect(svg).To(ContainSubstring(`<g class="heat-legend">`))
		Expect(svg).To(ContainSubstring(">low 1</text>"))
		Expect(svg).To(ContainSubstring(">5 high</text>"))
		Expect(svg).To(ContainSubstring(">no value</text>"))
		Expect(strings.Count(svg, "<rect")).To(Equal(24+1+4), "the strip, the empty box of the legend, and the 2×2 grid")
		Expect(strings.Index(svg, "heat-legend")).To(BeNumerically("<", strings.Index(svg, `rotate(-45)`)), "the legend above the column labels")
	})

	g.It("makes a narrow heatmap wide enough for its legend", func() {
		h, err := chart.BuildHeat([]string{"a", "a", "b"}, []string{"Mon", "Tue", "Mon"}, []float64{1, 5, 3})
		Expect(err).NotTo(HaveOccurred())
		svg := HeatSVG(h, "value", "row", "day", "")
		var w, ht int
		_, err = fmt.Sscanf(svg[strings.Index(svg, "viewBox"):], `viewBox="0 0 %d %d"`, &w, &ht)
		Expect(err).NotTo(HaveOccurred())
		Expect(w).To(BeNumerically(">=", 330), "two columns alone would be 226 wide")
	})
})

// wideDB gives a result in the wide form: databases × states, a text column in between.
type wideDB struct{}

func (wideDB) Run(_ context.Context, sql string, _ int) (*resultset.Result, error) {
	r := &resultset.Result{Columns: []string{"database", "active", "note", "idle"}}
	if strings.Contains(sql, "server_version_num") {
		return r, nil
	}
	r.AddRow([]*string{sp("duo"), sp("3"), sp("x"), sp("10")})
	r.AddRow([]*string{sp("nibble"), sp("1"), sp("y"), nil})
	return r, nil
}

type heatDB struct{}

func (heatDB) Run(_ context.Context, sql string, _ int) (*resultset.Result, error) {
	if strings.Contains(sql, "server_version_num") {
		return &resultset.Result{Columns: []string{"row", "day", "value"}}, nil
	}
	return heatResult(), nil
}

// heatResult: rows a and b, days Mon and Tue, values 1, 5 and 3; b/Tue has no value.
func heatResult() *resultset.Result {
	r := &resultset.Result{Columns: []string{"row", "day", "value"}}
	r.AddRow([]*string{sp("a"), sp("Mon"), sp("1")})
	r.AddRow([]*string{sp("a"), sp("Tue"), sp("5")})
	r.AddRow([]*string{sp("b"), sp("Mon"), sp("3")})
	return r
}

var _ = g.Describe("A report file", func() {
	var dir, path string
	g.BeforeEach(func() {
		dir = g.GinkgoT().TempDir()
		path = filepath.Join(dir, "reports.json")
	})

	g.It("starts empty when there is no file, and saves there", func() {
		s, err := LoadSpecs(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(s.Reports).To(BeEmpty())
		c := Templates()[1].Clone()
		Expect(c.Builtin).To(BeFalse(), "a copy of a template is the user's")
		c.Title = "My quick check"
		s.Reports = append(s.Reports, c)
		Expect(s.Save(false)).To(Succeed())
		again, err := LoadSpecs(path)
		Expect(err).NotTo(HaveOccurred())
		Expect(again.Reports).To(HaveLen(1))
		Expect(again.Reports[0].Title).To(Equal("My quick check"))
		Expect(again.Reports[0].QueryCount()).To(Equal(10))
	})

	g.It("keeps the file as it was in .bak at the first save", func() {
		Expect(os.WriteFile(path, []byte(`{"reports":[{"title":"Old","chapters":[]}]}`), 0o644)).To(Succeed())
		s, err := LoadSpecs(path)
		Expect(err).NotTo(HaveOccurred())
		s.Reports[0].Title = "New"
		Expect(s.Save(false)).To(Succeed())
		s.Reports[0].Title = "Newer"
		Expect(s.Save(false)).To(Succeed())
		bak, err := os.ReadFile(path + ".bak")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(bak)).To(ContainSubstring(`"Old"`))
	})

	g.It("does not overwrite a file changed by something else, unless forced", func() {
		Expect(os.WriteFile(path, []byte(`{"reports":[]}`), 0o644)).To(Succeed())
		s, err := LoadSpecs(path)
		Expect(err).NotTo(HaveOccurred())
		later := time.Now().Add(2 * time.Second)
		Expect(os.Chtimes(path, later, later)).To(Succeed())
		Expect(s.ChangedOnDisk()).To(BeTrue())
		Expect(s.Save(false)).To(MatchError(ErrReportsChanged))
		Expect(s.Save(true)).To(Succeed())
		Expect(s.ChangedOnDisk()).To(BeFalse())
	})

	g.It("knows which reports use a query", func() {
		s := &Specs{Reports: []*Spec{
			{Title: "A", Chapters: []*Chapter{{Title: "c1", Queries: []*Entry{{Query: 1001}, {Query: 1001}}}}},
			{Title: "B", Chapters: []*Chapter{{Title: "c2", Queries: []*Entry{{Query: 1002}}}}},
		}}
		Expect(s.UsesOf(1001)).To(Equal([]Use{{"A", "c1"}}))
		Expect(s.UsesOf(1002, 1001)).To(Equal([]Use{{"A", "c1"}, {"B", "c2"}}))
		Expect(s.UsesOf(7)).To(BeEmpty())
	})

	g.DescribeTable("is refused",
		func(bad string) {
			_, err := ParseSpecs([]byte(bad))
			Expect(err).To(HaveOccurred())
		},
		g.Entry("that is no JSON", `{`),
		g.Entry("with a report without a title", `{"reports":[{"title":" "}]}`),
		g.Entry("with a chapter without a title", `{"reports":[{"title":"r","chapters":[{"title":""}]}]}`),
		g.Entry("with an entry without a query", `{"reports":[{"title":"r","chapters":[{"title":"c","queries":[{"show":"table"}]}]}]}`),
		g.Entry("with an unknown show", `{"reports":[{"title":"r","chapters":[{"title":"c","queries":[{"query":1,"show":"graph"}]}]}]}`),
		g.Entry("with negative rows", `{"reports":[{"title":"r","chapters":[{"title":"c","queries":[{"query":1,"rows":-1}]}]}]}`),
	)

	g.It("may be empty", func() {
		s, err := ParseSpecs([]byte("  \n"))
		Expect(err).NotTo(HaveOccurred())
		Expect(s.Reports).To(BeEmpty())
	})
})

// same: what a report shows of a check, without the query nodes themselves.
func sameChecks(a, b *Definition) {
	Expect(b.Title).To(Equal(a.Title))
	Expect(b.Groups).To(HaveLen(len(a.Groups)))
	for i := range a.Groups {
		Expect(b.Groups[i].ID).To(Equal(a.Groups[i].ID))
		Expect(b.Groups[i].Checks).To(HaveLen(len(a.Groups[i].Checks)))
		for j, x := range a.Groups[i].Checks {
			y := b.Groups[i].Checks[j]
			Expect([]any{y.Title, y.Explain, y.SQL, y.MinVersion, y.Rule, y.Chart, y.Show, y.Rows, y.Problem, y.See}).
				To(Equal([]any{x.Title, x.Explain, x.SQL, x.MinVersion, x.Rule, x.Chart, x.Show, x.Rows, x.Problem, x.See}), x.Title)
		}
	}
}

var _ = g.Describe("A report file for QNReporter (.qnr)", func() {
	now := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

	g.It("carries a built-in report with every query, and gives the same report as the library", func() {
		for _, tpl := range Templates() {
			b, left := Export(tpl, builtinLook(), "QNibbler test", now)
			Expect(left).To(BeEmpty())
			Expect(b.Format).To(Equal("qnr"))
			Expect(b.Report.Builtin).To(BeFalse(), "an exported report is an ordinary report")
			path := filepath.Join(g.GinkgoT().TempDir(), "r.qnr")
			Expect(b.WriteFile(path)).To(Succeed())
			back, err := LoadBundle(path)
			Expect(err).NotTo(HaveOccurred())
			sameChecks(Build(tpl, builtinLook()), Build(back.Report, back.Lookup()))
		}
	})

	g.It("numbers the queries inside the file, copies a query used twice once, and takes look further along", func() {
		spec := &Spec{Title: "Mine", Chapters: []*Chapter{
			{Title: "A", Queries: []*Entry{{Query: 1004}, {Query: 1002, Rows: 5}}},
			{Title: "B", Queries: []*Entry{{Query: 1002, Title: "Again"}}}}}
		b, left := Export(spec, Libraries(ownLib(), querylib.Starter()), "QNibbler test", now)
		Expect(left).To(BeEmpty())
		Expect(b.Queries).To(HaveLen(3), "Further, Charted and Plain (look further of Further)")
		for i, q := range b.Queries {
			Expect(q.ID).To(Equal(i+1), "numbers of the file, not of the library")
		}
		Expect(b.Report.Chapters[0].Queries[0].Query).To(Equal(1))
		Expect(b.Report.Chapters[1].Queries[0].Query).To(Equal(2), "the same query, copied once")
		Expect(b.Queries[0].See).To(Equal(3))
		Expect(b.Queries[0].From).To(Equal("Mine / Further"))
		Expect(spec.Chapters[0].Queries[0].Query).To(Equal(1004), "the report itself is not changed")
		sameChecks(Build(spec, Libraries(ownLib(), querylib.Starter())), Build(b.Report, b.Lookup()))
	})

	g.It("leaves out queries with parameters or no longer there, and chapters left empty", func() {
		spec := &Spec{Title: "Mine", Chapters: []*Chapter{
			{Title: "A", Queries: []*Entry{{Query: 1001}, {Query: 1003}}},
			{Title: "B", Queries: []*Entry{{Query: 999999, Title: "Gone one"}}}}}
		b, left := Export(spec, Libraries(ownLib(), querylib.Starter()), "", now)
		Expect(left).To(Equal([]Left{{"A", "Detail", "needs {name} parameters"}, {"B", "Gone one", "no longer in the library"}}))
		Expect(b.Report.Chapters).To(HaveLen(1))
		Expect(b.Queries).To(HaveLen(1))
	})

	g.DescribeTable("refuses",
		func(file, want string) {
			_, err := ParseBundle([]byte(file))
			Expect(err).To(MatchError(ContainSubstring(want)))
		},
		g.Entry("another file", `{"reports": []}`, "not a QNReporter report file"),
		g.Entry("no JSON", `hello`, "not a QNReporter report file"),
		g.Entry("a newer format", `{"format": "qnr", "version": 2, "report": {"title": "T", "chapters": []}}`, "made by a newer QNibbler"),
		g.Entry("a query that is not in the file", `{"format": "qnr", "version": 1, "report": {"title": "T", "chapters": [{"title": "C", "queries": [{"query": 2}]}]},
			"queries": [{"id": 1, "name": "Q", "sql": "select 1"}]}`, "uses query 2, which is not in the report file"),
		g.Entry("a query without SQL", `{"format": "qnr", "version": 1, "report": {"title": "T", "chapters": []}, "queries": [{"id": 1, "name": "Q"}]}`, "has no SQL"),
		g.Entry("a report without title", `{"format": "qnr", "version": 1, "report": {"title": "", "chapters": []}, "queries": []}`, "has no title"),
	)
})
