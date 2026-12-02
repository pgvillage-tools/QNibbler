package report

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	g "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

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
	case strings.Contains(sql, "state, count(*)"):
		r.Columns = []string{"state", "sessions"}
		r.AddRow([]*string{sp("active"), sp("3")})
		r.AddRow([]*string{sp("idle"), sp("12")})
		r.AddRow([]*string{nil, sp("5")})
	default:
		r.Columns = []string{"x"}
	}
	return r, nil
}

var _ = g.Describe("The default checks", func() {
	g.It("are read without errors, at least 30 of them", func() {
		Expect(DefaultDefinition().CheckCount()).To(BeNumerically(">=", 30))
	})

	g.It("name queries of the built-in library to look further, at least 10", func() {
		lib := querylib.Starter()
		n := 0
		for _, grp := range DefaultDefinition().Groups {
			for _, c := range grp.Checks {
				if c.See == "" {
					continue
				}
				n++
				Expect(lib.Find(c.See)).NotTo(BeNil(), "check %q: see %q is not in the built-in library", c.Title, c.See)
			}
		}
		Expect(n).To(BeNumerically(">=", 10))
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
		rep = Run(context.Background(), &fakeDB{}, DefaultDefinition(),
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
		Expect(steps).To(Equal(DefaultDefinition().CheckCount() + 1))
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
		rep := Run(ctx, db, DefaultDefinition(), Meta{}, nil)
		Expect(db.calls).To(Equal(1))
		Expect(rep.Count(Skipped)).To(Equal(DefaultDefinition().CheckCount()))
	})
})

var _ = g.Describe("A check definition", func() {
	g.DescribeTable("is refused",
		func(bad string) {
			_, err := ParseDefinition([]byte(bad))
			Expect(err).To(HaveOccurred())
		},
		g.Entry("without groups", `{}`),
		g.Entry("with a group without a title", `{"groups":[{"title":""}]}`),
		g.Entry("with a check without SQL", `{"groups":[{"title":"g","checks":[{"title":"c"}]}]}`),
		g.Entry("with an unknown chart", `{"groups":[{"title":"g","checks":[{"title":"c","sql":"select 1","chart":{"type":"donut"}}]}]}`),
	)

	g.It("gives every group its own ID", func() {
		d, err := ParseDefinition([]byte(`{"groups":[{"title":"My Group!","checks":[{"title":"c","sql":"select 1"}]},{"title":"My group","checks":[]}]}`))
		Expect(err).NotTo(HaveOccurred())
		Expect(d.Groups[0].ID).To(Equal("my_group"))
		Expect(d.Groups[1].ID).To(Equal("my_group_"))
	})
})
