// Package report runs the database health checks and writes them as one
// self-contained HTML file: a health summary at the top, then every check with
// its explanation, a status, the result table and, where useful, a chart.
//
// The checks are data (checks.json, built in); a file in the same format can
// replace them (setting ReportChecksFile).
// A check can carry a status rule:
//
//	"status": {"col": 1, "warn_below": 99, "crit_below": 90, "message": "advice"}
//
// Rules: warn_above / crit_above / warn_below / crit_below (numbers, on column
// col of every row), warn_equals / crit_equals (text), warn_if_rows /
// crit_if_rows (any row is a finding), warn_above_rows (more than n rows).
package report

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"QNibbler/internal/resultset"
)

//go:embed checks.json
var defaultChecks []byte

// DefaultChecksJSON is the built-in check set, to save as a starting point.
func DefaultChecksJSON() []byte { return defaultChecks }

// Rule decides the status of a check from its result.
type Rule struct {
	Col           int      `json:"col"`
	WarnAbove     *float64 `json:"warn_above,omitempty"`
	CritAbove     *float64 `json:"crit_above,omitempty"`
	WarnBelow     *float64 `json:"warn_below,omitempty"`
	CritBelow     *float64 `json:"crit_below,omitempty"`
	WarnEquals    *string  `json:"warn_equals,omitempty"`
	CritEquals    *string  `json:"crit_equals,omitempty"`
	WarnIfRows    bool     `json:"warn_if_rows,omitempty"`
	CritIfRows    bool     `json:"crit_if_rows,omitempty"`
	WarnAboveRows *int     `json:"warn_above_rows,omitempty"`
	Message       string   `json:"message,omitempty"`
}

// ChartSpec asks for a chart of the result.
type ChartSpec struct {
	Type  string   `json:"type"` // bar or pie
	Label int      `json:"label"`
	Value int      `json:"value"`
	Max   *float64 `json:"max,omitempty"` // fixed axis end for bars, e.g. 100 for percentages
}

// Check is one query in the report.
type Check struct {
	Title      string     `json:"title"`
	Explain    string     `json:"explain,omitempty"`
	SQL        string     `json:"sql"`
	MinVersion int        `json:"min_version,omitempty"` // server_version_num, e.g. 150000
	Rule       *Rule      `json:"status,omitempty"`
	Chart      *ChartSpec `json:"chart,omitempty"`
	// See names the query in the library to look at when the check finds
	// something ("Activity / Idle in transaction"); used by the Advisor.
	See string `json:"see,omitempty"`
}

// Group is a chapter of the report.
type Group struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Checks []Check `json:"checks"`
}

// Definition is a complete check set.
type Definition struct {
	Title  string  `json:"title"`
	Groups []Group `json:"groups"`
}

// CheckCount gives the number of checks.
func (d *Definition) CheckCount() int {
	n := 0
	for _, g := range d.Groups {
		n += len(g.Checks)
	}
	return n
}

// DefaultDefinition is the built-in check set.
func DefaultDefinition() *Definition {
	d, err := ParseDefinition(defaultChecks)
	if err != nil {
		panic("checks.json is broken: " + err.Error()) // caught by the tests
	}
	return d
}

// LoadDefinition reads a check file; an empty path gives the built-in set.
func LoadDefinition(path string) (*Definition, error) {
	if strings.TrimSpace(path) == "" {
		return DefaultDefinition(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("report checks: %w", err)
	}
	d, err := ParseDefinition(data)
	if err != nil {
		return nil, fmt.Errorf("report checks %s: %w", path, err)
	}
	return d, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// ParseDefinition reads and checks a check set.
func ParseDefinition(data []byte) (*Definition, error) {
	var d Definition
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, err
	}
	if len(d.Groups) == 0 {
		return nil, fmt.Errorf("no groups")
	}
	if d.Title == "" {
		d.Title = "Database health report"
	}
	ids := map[string]bool{}
	for gi := range d.Groups {
		g := &d.Groups[gi]
		if g.Title == "" {
			return nil, fmt.Errorf("group %d has no title", gi+1)
		}
		if g.ID == "" {
			g.ID = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(g.Title), "_"), "_")
		}
		for ids[g.ID] {
			g.ID += "_"
		}
		ids[g.ID] = true
		for ci, c := range g.Checks {
			if strings.TrimSpace(c.SQL) == "" {
				return nil, fmt.Errorf("group %q, check %d (%q) has no sql", g.Title, ci+1, c.Title)
			}
			if c.Chart != nil && c.Chart.Type != "bar" && c.Chart.Type != "pie" {
				return nil, fmt.Errorf("check %q: chart type %q (use bar or pie)", c.Title, c.Chart.Type)
			}
		}
	}
	return &d, nil
}

// Status of a check.
type Status int

const (
	Info    Status = iota // no rule: information only
	OK                    // rule passed
	Skipped               // not run (version) or not allowed (privileges)
	Warn
	Error // the query failed
	Crit
)

// String is the label shown in the report.
func (s Status) String() string {
	return [...]string{"Info", "OK", "Skipped", "Warning", "Error", "Critical"}[s]
}

// Class is the CSS class.
func (s Status) Class() string {
	return [...]string{"info", "ok", "skipped", "warn", "error", "crit"}[s]
}

// Worse gives the more serious of two statuses.
func Worse(a, b Status) Status {
	if b > a {
		return b
	}
	return a
}

// Evaluate applies a rule to a result.
func Evaluate(rule *Rule, res *resultset.Result) (Status, string) {
	if rule == nil || res == nil {
		return Info, ""
	}
	n := len(res.Rows)
	status := OK
	reason := ""
	raise := func(s Status, why string) {
		if s > status {
			status, reason = s, why
		}
	}
	if rule.CritIfRows && n > 0 {
		raise(Crit, plural(n, "finding"))
	}
	if rule.WarnIfRows && n > 0 {
		raise(Warn, plural(n, "finding"))
	}
	if rule.WarnAboveRows != nil && n > *rule.WarnAboveRows {
		raise(Warn, fmt.Sprintf("%d rows (more than %d)", n, *rule.WarnAboveRows))
	}
	valueRule := rule.WarnAbove != nil || rule.CritAbove != nil || rule.WarnBelow != nil ||
		rule.CritBelow != nil || rule.WarnEquals != nil || rule.CritEquals != nil
	if valueRule && n > 0 {
		if rule.Col < 0 || rule.Col >= len(res.Columns) {
			return Error, fmt.Sprintf("status column %d does not exist", rule.Col)
		}
		col := res.Columns[rule.Col]
		for i := 0; i < n; i++ {
			if res.IsNull(i, rule.Col) {
				continue
			}
			cell := strings.TrimSpace(res.Rows[i][rule.Col])
			where := fmt.Sprintf("%s = %s", col, cell)
			if len(res.Columns) > 1 && rule.Col != 0 {
				where = fmt.Sprintf("%s: %s", res.Cell(i, 0), where)
			}
			if rule.CritEquals != nil && sameValue(cell, *rule.CritEquals) {
				raise(Crit, where)
			}
			if rule.WarnEquals != nil && sameValue(cell, *rule.WarnEquals) {
				raise(Warn, where)
			}
			v, ok := resultset.ParseNumber(cell)
			if !ok {
				continue
			}
			switch {
			case rule.CritAbove != nil && v > *rule.CritAbove:
				raise(Crit, fmt.Sprintf("%s (above %s)", where, num(*rule.CritAbove)))
			case rule.CritBelow != nil && v < *rule.CritBelow:
				raise(Crit, fmt.Sprintf("%s (below %s)", where, num(*rule.CritBelow)))
			case rule.WarnAbove != nil && v > *rule.WarnAbove:
				raise(Warn, fmt.Sprintf("%s (above %s)", where, num(*rule.WarnAbove)))
			case rule.WarnBelow != nil && v < *rule.WarnBelow:
				raise(Warn, fmt.Sprintf("%s (below %s)", where, num(*rule.WarnBelow)))
			}
		}
	}
	return status, reason
}

// sameValue compares case-insensitively; true/t and false/f are the same,
// so check files written for psql-style t/f keep working.
func sameValue(cell, want string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		switch s {
		case "t":
			return "true"
		case "f":
			return "false"
		}
		return s
	}
	return norm(cell) == norm(want)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// CheckResult is a check after running.
type CheckResult struct {
	Check    Check
	Anchor   string
	Result   *resultset.Result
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
}

// Report is a complete run.
type Report struct {
	Title         string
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
	rep := &Report{Title: def.Title, Meta: meta}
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
