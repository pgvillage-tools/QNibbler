// Package report runs a report and writes it as one self-contained HTML file:
// a health summary at the top, then every query of every chapter with its
// explanation, a status, the result table and, where it has one, a chart.
//
// A report is data (see spec.go): chapters of queries from the query library,
// named by their internal number. Build turns a report and the libraries into
// a Definition, Run runs it, WriteHTML writes it. The status rules are those
// of internal/status, from the query or from the report entry.
package report

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
	"QNibbler/internal/status"
)

// Rule decides the status of a check from its result (see internal/status).
type Rule = status.Rule

// ChartSpec is the chart of a query, as the query library has it.
type ChartSpec struct {
	Type  string // bar, pie, line or heatmap
	Label int    // label column (heatmap: rows)
	Value int    // value column
	Col   int    // heatmap: the column of the heatmap columns
	Wide  bool   // heatmap in the wide form: Label gives the rows, every number column is a heatmap column
	Color string // a palette colour name; empty is blue
}

// Check is one query in the report, ready to run.
type Check struct {
	Title      string
	Explain    string
	SQL        string
	MinVersion int // server_version_num, e.g. 150000
	Rule       *Rule
	Chart      *ChartSpec
	Show       string // table, chart or both
	Rows       int    // rows shown; 0 is all
	// Problem: the check cannot run (the query was removed, it needs
	// parameters); it is shown as a failed check with this text.
	Problem string
	// Query is the library query (nil when it was removed).
	Query *querylib.Node
	// See is the path of the query to look at when the check finds something
	// ("Built-in / Activity / Idle in transaction"); SeeQuery is that query.
	See      string
	SeeQuery *querylib.Node
}

// Group is a chapter of the report.
type Group struct {
	ID     string
	Title  string
	Intro  string
	Checks []Check
}

// Definition is a report ready to run.
type Definition struct {
	Title    string
	Subtitle string
	Intro    string
	Groups   []Group
}

// CheckCount gives the number of checks.
func (d *Definition) CheckCount() int {
	n := 0
	for _, g := range d.Groups {
		n += len(g.Checks)
	}
	return n
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Status of a check.
type Status = status.Status

const (
	Info    = status.Info    // no rule: information only
	OK      = status.OK      // rule passed
	Skipped = status.Skipped // not run (version) or not allowed (privileges)
	Warn    = status.Warn
	Error   = status.Error // the query failed
	Crit    = status.Crit
)

// Worse gives the more serious of two statuses.
func Worse(a, b Status) Status { return status.Worse(a, b) }

// Evaluate applies a rule to a result (see internal/status).
func Evaluate(rule *Rule, res *resultset.Result) (Status, string) { return status.Evaluate(rule, res) }

// CheckResult is a check after running.
type CheckResult struct {
	Check    Check
	Anchor   string
	Result   *resultset.Result // the whole result (the status rule looks at all of it)
	Shown    *resultset.Result // what the report shows: the first Rows rows
	Err      string
	Status   Status
	Reason   string
	Advice   string
	Duration time.Duration
}

// GroupResult is a group after running.
type GroupResult struct {
	Group  Group
	Checks []CheckResult
	Status Status
}

// Meta describes the report run.
type Meta struct {
	Connection      string // redacted connection string
	Generated       time.Time
	ReporterVersion string
	Reporter        string // the program that made the report; empty is QNibbler
}

// ReporterName is the program that made the report: QNibbler or QNReporter.
func (m Meta) ReporterName() string {
	if m.Reporter == "" {
		return "QNibbler"
	}
	return m.Reporter
}

// ReporterKind says what that program is, for the footer.
func (m Meta) ReporterKind() string {
	if m.Reporter == "QNReporter" {
		return "Nibble-IT PostgreSQL report generator"
	}
	return "Nibble-IT PostgreSQL Database Browser"
}

// Report is a complete run.
type Report struct {
	Title         string
	Subtitle      string
	Intro         string
	Meta          Meta
	ServerVersion string
	VersionNum    int
	Groups        []GroupResult
	Duration      time.Duration
}

// Count gives the number of checks with a status.
func (r *Report) Count(s Status) int {
	n := 0
	for _, g := range r.Groups {
		for _, c := range g.Checks {
			if c.Status == s {
				n++
			}
		}
	}
	return n
}

// Unrated reports whether no check in the report was rated: no query had a
// status rule, and none failed. The summary then says "For information".
func (r *Report) Unrated() bool {
	return r.Count(OK)+r.Count(Warn)+r.Count(Error)+r.Count(Crit) == 0
}

// Overall is the worst status in the report.
func (r *Report) Overall() Status {
	s := Info
	for _, g := range r.Groups {
		s = Worse(s, g.Status)
	}
	return s
}

// Findings lists the checks with a warning, error or critical status, worst first.
func (r *Report) Findings() []CheckResult {
	var out []CheckResult
	for _, s := range []Status{Crit, Error, Warn} {
		for _, g := range r.Groups {
			for _, c := range g.Checks {
				if c.Status == s {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// Querier runs SQL (pg.Session implements it).
type Querier interface {
	Run(ctx context.Context, sql string, maxRows int) (*resultset.Result, error)
}

// MaxRowsPerCheck is the most rows a check shows in the report.
const MaxRowsPerCheck = 500

// Progress is told about each check before it runs.
type Progress func(done, total int, title string)

// Run runs all checks. Cancelling ctx stops between checks (the GUI cancels the
// running statement on the server itself); the checks done so far are kept.
func Run(ctx context.Context, q Querier, def *Definition, meta Meta, progress Progress) *Report {
	start := time.Now()
	rep := &Report{Title: def.Title, Subtitle: def.Subtitle, Intro: def.Intro, Meta: meta}
	if rep.Meta.Generated.IsZero() {
		rep.Meta.Generated = start
	}
	qctx := context.WithoutCancel(ctx) // never break the connection mid-statement
	if res, err := q.Run(qctx, "select current_setting('server_version_num'), current_setting('server_version')", 1); err == nil && len(res.Rows) == 1 {
		rep.VersionNum, _ = strconv.Atoi(strings.TrimSpace(res.Cell(0, 0)))
		rep.ServerVersion = res.Cell(0, 1)
	}
	total, done := def.CheckCount(), 0
	for _, g := range def.Groups {
		gr := GroupResult{Group: g, Status: Info}
		for i, c := range g.Checks {
			cr := CheckResult{Check: c, Anchor: fmt.Sprintf("%s_%d", g.ID, i+1)}
			if progress != nil {
				progress(done, total, c.Title)
			}
			switch {
			case c.Problem != "":
				cr.Status, cr.Reason = Error, c.Problem
			case ctx.Err() != nil:
				cr.Status, cr.Reason = Skipped, "report cancelled"
			case c.MinVersion > 0 && rep.VersionNum > 0 && rep.VersionNum < c.MinVersion:
				cr.Status, cr.Reason = Skipped, "needs PostgreSQL "+versionName(c.MinVersion)+" or later"
			default:
				t := time.Now()
				res, err := q.Run(qctx, c.SQL, MaxRowsPerCheck)
				cr.Duration = time.Since(t)
				if err != nil {
					cr.Err = err.Error()
					cr.Status, cr.Reason = Error, firstLine(cr.Err)
					if strings.Contains(cr.Err, "SQLSTATE 42501") { // insufficient privilege
						cr.Status, cr.Reason = Skipped, "not allowed for this user: "+firstLine(cr.Err)
					}
				} else {
					cr.Result = res
					cr.Shown = res
					if c.Rows > 0 && len(res.Rows) > c.Rows {
						cr.Shown = res.Head(c.Rows)
					}
					cr.Status, cr.Reason = Evaluate(c.Rule, res)
					if c.Rule != nil && (cr.Status == Warn || cr.Status == Crit) {
						cr.Advice = c.Rule.Message
					}
				}
			}
			done++
			gr.Status = Worse(gr.Status, cr.Status)
			gr.Checks = append(gr.Checks, cr)
		}
		rep.Groups = append(rep.Groups, gr)
	}
	if progress != nil {
		progress(total, total, "")
	}
	rep.Duration = time.Since(start)
	return rep
}

func versionName(num int) string {
	if num >= 100000 {
		return strconv.Itoa(num / 10000)
	}
	return fmt.Sprintf("%d.%d", num/10000, num/100%100)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// WriteFile writes the report as HTML via a temporary file in the same folder,
// so a failed run never leaves half a report behind.
func WriteFile(path string, r *Report) error {
	if path == "" {
		return fmt.Errorf("no file name for the report")
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".qnibbler-report-*.html")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if err := r.WriteHTML(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
