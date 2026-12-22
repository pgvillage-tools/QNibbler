package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/pg"
	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
	"QNibbler/internal/resultset"
)

func sp(s string) *string { return &s }

// fakeDB answers every query; the cache hit ratio is critical, the rest has no rows.
type fakeDB struct {
	closed bool
	params pg.Params
}

func (f *fakeDB) Run(_ context.Context, sql string, _ int) (*resultset.Result, error) {
	r := &resultset.Result{Duration: time.Millisecond}
	switch {
	case strings.Contains(sql, "server_version_num"):
		r.Columns = []string{"n", "v"}
		r.AddRow([]*string{sp("170002"), sp("17.2")})
	case strings.Contains(sql, "blks_hit"):
		r.Columns = []string{"database", "cache_hit_pct"}
		r.AddRow([]*string{sp("sales"), sp("85.10")})
	case strings.Contains(sql, "nr_of_tables"):
		r.Columns = []string{"schemaname", "nr_of_tables"}
		r.AddRow([]*string{sp("app"), sp("37")})
	default:
		r.Columns = []string{"x"}
	}
	return r, nil
}

func (f *fakeDB) Close(context.Context) error { f.closed = true; return nil }

var _ = Describe("QNReporter", func() {
	var dir string
	var db *fakeDB
	var stdout, stderr *bytes.Buffer
	open := func(_ context.Context, p pg.Params) (session, error) { db.params = p; return db, nil }
	runWith := func(args ...string) int {
		return run(args, stdout, stderr, open)
	}
	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		db = &fakeDB{}
		stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	})

	It("runs a built-in report read-only and writes the HTML, with one line on the screen", func() {
		out := filepath.Join(dir, "{report}-{host}-{db}-{date}.html")
		code := runWith("--report", "quick check", "--host", "db1", "--db", "sales", "--user", "monitor", "--out", out)
		Expect(stderr.String()).To(BeEmpty())
		Expect(code).To(Equal(exitCritical), "the cache hit ratio is critical")
		want := filepath.Join(dir, "Quick_check-db1-sales-"+time.Now().Format("2006-01-02")+".html")
		Expect(stdout.String()).To(HavePrefix("Quick check – db1/sales: 1 critical,"))
		Expect(stdout.String()).To(HaveSuffix("→ " + want + "\n"))
		html, err := os.ReadFile(want)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(html)).To(ContainSubstring("<td>Reporter version</td><td>QNReporter dev</td>"))
		Expect(string(html)).To(ContainSubstring("Nibble-IT PostgreSQL report generator"))
		Expect(string(html)).To(ContainSubstring("host=&#39;db1&#39;"))
		Expect(db.params.ReadOnly).To(BeTrue(), "always read-only")
		Expect(db.params.StatementTimeout).To(Equal(120 * time.Second))
		Expect(db.params.AppName).To(Equal("QNReporter"))
		Expect(db.closed).To(BeTrue())
	})

	It("runs an exported report file with its own numbers and own status rule", func() {
		lib, err := querylib.Parse([]byte(`{"next_id": 1002, "queries": [{"name": "Mine", "children": [
			{"name": "Table count", "query_id": 1001, "sql": "select schemaname, count(*) nr_of_tables from pg_tables group by 1"}]}]}`), "test")
		Expect(err).NotTo(HaveOccurred())
		spec := &report.Spec{Title: "Weekly", Chapters: []*report.Chapter{{Title: "Tables", Queries: []*report.Entry{
			{Query: 1001, Status: &report.Rule{Column: "nr_of_tables", WarnAbove: func() *float64 { v := 10.0; return &v }()}}}}}}
		b, _ := report.Export(spec, report.Libraries(lib, querylib.Starter()), "test", time.Now())
		file := filepath.Join(dir, "weekly.qnr")
		Expect(b.WriteFile(file)).To(Succeed())

		code := runWith("--file", file, "--host", "db1", "--db", "sales", "--out", filepath.Join(dir, "w.html"))
		Expect(stderr.String()).To(BeEmpty())
		Expect(code).To(Equal(exitWarning), "37 tables, warning above 10")
		Expect(stdout.String()).To(HavePrefix("Weekly – db1/sales: 0 critical, 1 warning, 0 failed, 0 passed"))
	})

	It("lists a report without connecting", func() {
		Expect(runWith("--list", "Health report")).To(Equal(exitOK))
		Expect(stdout.String()).To(ContainSubstring("1. Database information"))
		Expect(stdout.String()).To(ContainSubstring("   - Cache hit ratio per database  (status rule)"))
		Expect(db.params).To(Equal(pg.Params{}), "no connection")
		Expect(stdout.String()).To(HaveSuffix("\n7 chapters, 31 queries\n"))
		stdout.Reset()
		file := filepath.Join(dir, "one.qnr")
		b, _ := report.Export(&report.Spec{Title: "One", Chapters: []*report.Chapter{{Title: "C", Queries: []*report.Entry{{Query: 1}}}}},
			report.Libraries(nil, querylib.Starter()), "test", time.Now())
		Expect(b.WriteFile(file)).To(Succeed())
		Expect(runWith("--list", file)).To(Equal(exitOK))
		Expect(stdout.String()).To(Equal("One\n\n1. C\n   - Server version and uptime\n\n1 chapter, 1 query\n"))
	})

	It("says what is wrong, writes nothing and exits 3", func() {
		Expect(runWith("--report", "Weekly check", "--out", filepath.Join(dir, "x.html"))).To(Equal(exitNoReport))
		Expect(stderr.String()).To(ContainSubstring(`QNReporter: no built-in report "Weekly check" (there are: "Health report", "Quick check"`))

		stderr.Reset()
		failing := func(context.Context, pg.Params) (session, error) {
			return nil, errors.New("password authentication failed")
		}
		Expect(run([]string{"--report", "Quick check", "--host", "db1", "--db", "sales", "--out", filepath.Join(dir, "x.html")}, stdout, stderr, failing)).
			To(Equal(exitNoReport))
		// the real driver fills in the user and port from the environment, as psql does:
		// "robert@db1:5432/sales"; the stand-in in some test setups does not
		Expect(stderr.String()).To(MatchRegexp(`cannot connect to (\S+@)?db1(:\d+)?(/sales)?: password authentication failed`))
		_, statErr := os.Stat(filepath.Join(dir, "x.html"))
		Expect(os.IsNotExist(statErr)).To(BeTrue(), "no report written")

		stderr.Reset()
		Expect(runWith("--file", filepath.Join(dir, "missing.qnr"))).To(Equal(exitNoReport))
		Expect(stderr.String()).To(ContainSubstring("missing.qnr"))
	})

	It("writes a summary for a monitoring system, with the findings worst first", func() {
		file := filepath.Join(dir, "{host}-summary.json")
		code := runWith("--report", "Quick check", "--host", "db1", "--db", "sales",
			"--out", filepath.Join(dir, "q.html"), "--summary", file)
		Expect(code).To(Equal(exitCritical))
		data, err := os.ReadFile(filepath.Join(dir, "db1-summary.json"))
		Expect(err).NotTo(HaveOccurred())
		var sum summaryFile
		Expect(json.Unmarshal(data, &sum)).To(Succeed())
		Expect(sum.Report).To(Equal("Quick check"))
		Expect([]string{sum.Host, sum.DB, sum.Overall}).To(Equal([]string{"db1", "sales", "critical"}))
		Expect(sum.ExitCode).To(Equal(exitCritical))
		Expect(sum.Counts.Critical).To(Equal(1))
		Expect(sum.HTML).To(Equal(filepath.Join(dir, "q.html")))
		Expect(sum.Findings).NotTo(BeEmpty())
		Expect(sum.Findings[0].Status).To(Equal("critical"))
		Expect(sum.Findings[0].Check).To(ContainSubstring("Cache hit ratio"))
		Expect(sum.Error).To(BeEmpty())
		Expect(stdout.String()).To(HavePrefix("Quick check – db1/sales:"), "the line on the screen as always")
	})

	It("writes the summary to the standard output with -, the line then on the standard error", func() {
		code := runWith("--report", "Quick check", "--host", "db1", "--db", "sales",
			"--out", filepath.Join(dir, "q.html"), "--summary", "-")
		Expect(code).To(Equal(exitCritical))
		var sum summaryFile
		Expect(json.Unmarshal(stdout.Bytes(), &sum)).To(Succeed(), "only JSON on the standard output")
		Expect(sum.ExitCode).To(Equal(exitCritical))
		Expect(stderr.String()).To(HavePrefix("Quick check – db1/sales:"))
	})

	It("writes the summary also when there is no report, with the error", func() {
		failing := func(context.Context, pg.Params) (session, error) {
			return nil, errors.New("password authentication failed")
		}
		file := filepath.Join(dir, "s.json")
		Expect(run([]string{"--report", "Quick check", "--host", "db1", "--db", "sales", "--summary", file,
			"--out", filepath.Join(dir, "x.html")}, stdout, stderr, failing)).To(Equal(exitNoReport))
		data, err := os.ReadFile(file)
		Expect(err).NotTo(HaveOccurred())
		var sum summaryFile
		Expect(json.Unmarshal(data, &sum)).To(Succeed())
		Expect(sum.ExitCode).To(Equal(exitNoReport))
		Expect(sum.Error).To(ContainSubstring("password authentication failed"))
		Expect(sum.HTML).To(BeEmpty())
		Expect(sum.Counts).To(BeNil())
		Expect(sum.Findings).To(BeEmpty())
		Expect(string(data)).To(ContainSubstring(`"findings": []`))
	})

	DescribeTable("refuses wrong options",
		func(want string, args []string) {
			Expect(runWith(args...)).To(Equal(exitNoReport))
			Expect(stderr.String()).To(ContainSubstring(want))
		},
		Entry("no report", "say which report", []string{"--host", "db1"}),
		Entry("both", "not both", []string{"--file", "a.qnr", "--report", "Quick check"}),
		Entry("a loose word", `unexpected "Quick"`, []string{"--report", "Health", "Quick"}),
		Entry("an unknown option", "flag provided but not defined: -password", []string{"--password", "secret"}),
		Entry("a summary with --list", "--summary is for a run", []string{"--summary", "s.json", "--list", "Quick check"}),
		Entry("a wrong sslmode", `--sslmode "maybe"`, []string{"--report", "Quick check", "--sslmode", "maybe"}),
	)

	It("shows its version and help", func() {
		Expect(runWith("--version")).To(Equal(exitOK))
		Expect(stdout.String()).To(Equal("QNReporter dev\n"))
		Expect(runWith("--help")).To(Equal(exitOK))
		Expect(stderr.String()).To(ContainSubstring("The password comes from ~/.pgpass or PGPASSWORD only."))
	})

	It("fills in the output name", func() {
		now := time.Date(2026, 12, 15, 6, 5, 0, 0, time.Local)
		p := pg.Params{Host: "db1.acme.nl", Database: "sales"}
		Expect(outName("/r/{host}-{db}-{date}-{time}.html", "Health report", p, now)).To(Equal("/r/db1.acme.nl-sales-2026-12-15-0605.html"))
		Expect(outName("", "Health report", p, now)).To(Equal("Health_report-db1.acme.nl-sales-2026-12-15.html"))
		Expect(outName("{host}.html", "x", pg.Params{Host: "/var/run/postgresql"}, now)).To(Equal("local.html"), "the Unix socket")
	})

	It("has an exit code for the worst result; failed checks count as a warning", func() {
		rep := func(s ...report.Status) *report.Report {
			g := report.GroupResult{}
			for _, x := range s {
				g.Checks = append(g.Checks, report.CheckResult{Status: x})
			}
			return &report.Report{Groups: []report.GroupResult{g}}
		}
		Expect(exitCode(rep(report.OK, report.Info))).To(Equal(exitOK))
		Expect(exitCode(rep(report.OK, report.Warn))).To(Equal(exitWarning))
		Expect(exitCode(rep(report.OK, report.Error))).To(Equal(exitWarning))
		Expect(exitCode(rep(report.Warn, report.Crit))).To(Equal(exitCritical))
		Expect(exitCode(rep(report.Skipped))).To(Equal(exitOK))
	})
})
