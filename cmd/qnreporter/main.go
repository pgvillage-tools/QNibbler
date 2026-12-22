// QNReporter writes a QNibbler report from the command line, for weekly
// reports run by cron or a systemd timer on a server without a desktop. It runs
// a report file exported from QNibbler (.qnr) or a built-in report against one
// database, read-only, and writes the same HTML as QNibbler.
//
//	QNReporter --file weekly.qnr --host db1 --db sales --user monitor --out /var/reports/{host}-{db}-{date}.html
//	QNReporter --report "Health report" --out health.html        (PG* variables, ~/.pgpass)
//	QNReporter --list weekly.qnr
//
// The connection is as with psql: --host --port --db --user --sslmode, or the
// PGHOST, PGPORT, PGDATABASE, PGUSER, PGSSLMODE and PGSERVICE variables; the
// password only from ~/.pgpass or PGPASSWORD, never on the command line.
//
// Exit code: 0 all is well (or only information), 1 warnings or failed checks,
// 2 critical, 3 no report (wrong options, no connection, file not written).
//
// --summary FILE (or - for the standard output) also writes the result as
// JSON for a monitoring system: the counts, the overall status, the exit code
// and every finding; also when there is no report (exit 3), with the error.
//
// A pure Go program (no window, no C): one file that runs on any server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"QNibbler/internal/pg"
	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
)

// version is set when building a package (-ldflags "-X main.version=2.12.0").
var version = "dev"

// Exit codes.
const (
	exitOK       = 0
	exitWarning  = 1
	exitCritical = 2
	exitNoReport = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, connect))
}

// options are the command line.
type options struct {
	file, report, out, summary    string
	host, port, db, user, sslmode string
	timeout                       int
	list, version                 bool
}

const usage = `QNReporter %s – writes a QNibbler report from the command line.

  QNReporter --file weekly.qnr [connection] --out /var/reports/{host}-{db}-{date}.html
  QNReporter --report "Health report" [connection] --out health.html
  QNReporter --list weekly.qnr          (or --list "Health report")

Report (one of):
  --file FILE       a report file exported from QNibbler (Report builder › Export…)
  --report NAME     a built-in report: %s
Connection (as psql; empty: PGHOST, PGPORT, PGDATABASE, PGUSER, PGSSLMODE, PGSERVICE):
  --host HOST  --port PORT  --db DATABASE  --user USER  --sslmode MODE
  The password comes from ~/.pgpass or PGPASSWORD only.
Output:
  --out FILE        the HTML report; {host} {db} {date} {time} {report} are filled in
                    (default {report}-{host}-{db}-{date}.html)
  --summary FILE    also the result as JSON (counts, findings, exit code), also when
                    there is no report; - is the standard output (the line on the
                    screen then goes to the standard error); placeholders as --out
  --timeout SEC     statement timeout per query (default 120)
Other:
  --list            show the chapters and queries of the report, run nothing
  --version, --help

Always read-only. Exit code: 0 OK or information, 1 warnings or failed checks,
2 critical, 3 no report.
`

func builtinNames() string {
	var names []string
	for _, t := range report.Templates() {
		names = append(names, `"`+t.Title+`"`)
	}
	return strings.Join(names, ", ")
}

// parse reads the command line; --list takes the file or report name as its
// argument too (QNReporter --list weekly.qnr).
func parse(args []string, stderr io.Writer) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("QNReporter", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.file, "file", "", "")
	fs.StringVar(&o.report, "report", "", "")
	fs.StringVar(&o.out, "out", "", "")
	fs.StringVar(&o.summary, "summary", "", "")
	fs.StringVar(&o.host, "host", "", "")
	fs.StringVar(&o.port, "port", "", "")
	fs.StringVar(&o.db, "db", "", "")
	fs.StringVar(&o.user, "user", "", "")
	fs.StringVar(&o.sslmode, "sslmode", "", "")
	fs.IntVar(&o.timeout, "timeout", 120, "")
	fs.BoolVar(&o.list, "list", false, "")
	fs.BoolVar(&o.version, "version", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(stderr, usage, version, builtinNames())
			return nil, err
		}
		return nil, err
	}
	rest := fs.Args()
	if o.list && len(rest) == 1 && o.file == "" && o.report == "" {
		if strings.HasSuffix(strings.ToLower(rest[0]), report.BundleExt) {
			o.file = rest[0]
		} else {
			o.report = rest[0]
		}
		rest = nil
	}
	switch {
	case o.version:
		return o, nil
	case len(rest) > 0:
		return nil, fmt.Errorf("unexpected %q (options start with --; see --help)", strings.Join(rest, " "))
	case o.file == "" && o.report == "":
		return nil, fmt.Errorf("say which report: --file FILE.qnr or --report NAME (see --help)")
	case o.file != "" && o.report != "":
		return nil, fmt.Errorf("give --file or --report, not both")
	case o.list && o.summary != "":
		return nil, fmt.Errorf("--summary is for a run, not with --list")
	case o.timeout < 0:
		return nil, fmt.Errorf("--timeout must be 0 (none) or more seconds")
	}
	if o.sslmode != "" {
		ok := false
		for _, m := range pg.SSLModes {
			ok = ok || m == o.sslmode
		}
		if !ok {
			return nil, fmt.Errorf("--sslmode %q (use %s)", o.sslmode, strings.Join(pg.SSLModes, ", "))
		}
	}
	return o, nil
}

// load gives the report and where its queries are.
func load(o *options) (*report.Spec, report.Lookup, error) {
	if o.file != "" {
		b, err := report.LoadBundle(o.file)
		if err != nil {
			return nil, nil, err
		}
		return b.Report, b.Lookup(), nil
	}
	for _, t := range report.Templates() {
		if strings.EqualFold(strings.TrimSpace(o.report), t.Title) {
			return t, report.Libraries(nil, querylib.Starter()), nil
		}
	}
	return nil, nil, fmt.Errorf("no built-in report %q (there are: %s; your own reports: export them in QNibbler and use --file)",
		o.report, builtinNames())
}

// listing shows a report: chapters and their queries, with where they came from.
func listing(sp *report.Spec, look report.Lookup) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", sp.Title)
	if sp.Subtitle != "" {
		fmt.Fprintf(&b, "%s\n", sp.Subtitle)
	}
	d := report.Build(sp, look)
	for i, g := range d.Groups {
		fmt.Fprintf(&b, "\n%d. %s\n", i+1, g.Title)
		for _, c := range g.Checks {
			line := "   - " + c.Title
			if c.Rule != nil && !c.Rule.IsEmpty() {
				line += "  (status rule)"
			}
			if c.Problem != "" {
				line += "  (cannot run: " + c.Problem + ")"
			}
			fmt.Fprintln(&b, line)
		}
	}
	fmt.Fprintf(&b, "\n%s, %s\n", plural(len(d.Groups), "chapter", "chapters"), plural(d.CheckCount(), "query", "queries"))
	return b.String()
}

// session is what run needs of a connection.
type session interface {
	report.Querier
	Close(ctx context.Context) error
}

// connector opens the connection (the tests give their own).
type connector func(ctx context.Context, p pg.Params) (session, error)

func connect(ctx context.Context, p pg.Params) (session, error) { return pg.Connect(ctx, p) }

// outName fills in the placeholders of --out.
func outName(pattern string, title string, p pg.Params, now time.Time) string {
	if pattern == "" {
		pattern = "{report}-{host}-{db}-{date}.html"
	}
	host := p.Host
	if host == "" || strings.HasPrefix(host, "/") {
		host = "local" // the Unix socket
	}
	return strings.NewReplacer(
		"{host}", safe(host), "{db}", safe(p.Database), "{report}", safe(title),
		"{date}", now.Format("2006-01-02"), "{time}", now.Format("1504"),
	).Replace(pattern)
}

// safe makes a value usable in a file name.
func safe(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, strings.TrimSpace(s))
	if s == "" {
		return "_"
	}
	return s
}

// exitCode follows the worst result: failed checks count as a warning (the
// report is not complete).
func exitCode(r *report.Report) int {
	switch {
	case r.Count(report.Crit) > 0:
		return exitCritical
	case r.Count(report.Warn) > 0 || r.Count(report.Error) > 0:
		return exitWarning
	}
	return exitOK
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// summary is the one line on the screen.
func summary(r *report.Report, where, path string) string {
	counts := fmt.Sprintf("%d critical, %s, %d failed, %d passed",
		r.Count(report.Crit), plural(r.Count(report.Warn), "warning", "warnings"), r.Count(report.Error), r.Count(report.OK))
	if r.Unrated() {
		counts = "for information, " + plural(r.Count(report.Info), "query", "queries") + " without a status rule"
	}
	return fmt.Sprintf("%s – %s: %s → %s", r.Title, where, counts, path)
}

// summaryFile is what --summary writes.
type summaryFile struct {
	Report    string         `json:"report"`
	Host      string         `json:"host,omitempty"`
	DB        string         `json:"db,omitempty"`
	Generated string         `json:"generated"`
	Overall   string         `json:"overall,omitempty"` // ok, info, warning, failed or critical
	ExitCode  int            `json:"exit_code"`
	Counts    *summaryCounts `json:"counts,omitempty"`
	Findings  []finding      `json:"findings"`
	HTML      string         `json:"html,omitempty"`
	Error     string         `json:"error,omitempty"`
}

type summaryCounts struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Failed   int `json:"failed"`
	OK       int `json:"ok"`
	Info     int `json:"info"`
	Skipped  int `json:"skipped"`
}

// finding is a check with a warning, a failure or a critical status.
type finding struct {
	Chapter string `json:"chapter"`
	Check   string `json:"check"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
}

// statusWord is a status in the summary file.
func statusWord(s report.Status) string {
	switch s {
	case report.Crit:
		return "critical"
	case report.Warn:
		return "warning"
	case report.Error:
		return "failed"
	case report.OK:
		return "ok"
	}
	return "info" // also skipped checks: they decide nothing
}

// fill puts the result of a report in the summary, worst findings first.
func (f *summaryFile) fill(r *report.Report) {
	f.Overall = statusWord(r.Overall())
	f.Counts = &summaryCounts{Critical: r.Count(report.Crit), Warning: r.Count(report.Warn), Failed: r.Count(report.Error),
		OK: r.Count(report.OK), Info: r.Count(report.Info), Skipped: r.Count(report.Skipped)}
	for _, s := range []report.Status{report.Crit, report.Error, report.Warn} {
		for _, g := range r.Groups {
			for _, c := range g.Checks {
				if c.Status != s {
					continue
				}
				why := c.Reason
				if why == "" {
					why = c.Err
				}
				f.Findings = append(f.Findings, finding{Chapter: g.Group.Title, Check: c.Check.Title, Status: statusWord(s), Reason: why})
			}
		}
	}
}

// write writes the summary to path, or to stdout for -.
func (f *summaryFile) write(path string, stdout io.Writer) error {
	if f.Findings == nil {
		f.Findings = []finding{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path == "-" {
		_, err = stdout.Write(data)
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func run(args []string, stdout, stderr io.Writer, open connector) int {
	o, err := parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "QNReporter: %v\n", err)
		return exitNoReport
	}
	if o.version {
		fmt.Fprintf(stdout, "QNReporter %s\n", version)
		return exitOK
	}
	sum := &summaryFile{Report: o.report, Generated: time.Now().Format(time.RFC3339)}
	if o.file != "" {
		sum.Report = o.file
	}
	code := runReport(o, stdout, stderr, open, sum)
	if o.summary != "" && !o.list {
		sum.ExitCode = code
		path := o.summary
		if path != "-" {
			now, _ := time.Parse(time.RFC3339, sum.Generated)
			host, db := sum.Host, sum.DB
			if host == "" { // no connection made: as asked
				host, db = o.host, o.db
			}
			path = outName(path, sum.Report, pg.Params{Host: host, Database: db}, now)
		}
		if err := sum.write(path, stdout); err != nil {
			fmt.Fprintf(stderr, "QNReporter: writing the summary: %v\n", err)
			return exitNoReport
		}
	}
	return code
}

// runReport runs the report of o and fills in sum.
func runReport(o *options, stdout, stderr io.Writer, open connector, sum *summaryFile) int {
	fail := func(format string, a ...any) int {
		sum.Error = fmt.Sprintf(format, a...)
		fmt.Fprintf(stderr, "QNReporter: %s\n", sum.Error)
		return exitNoReport
	}
	screen := stdout
	if o.summary == "-" {
		screen = stderr // the standard output is the JSON
	}
	sp, look, err := load(o)
	if err != nil {
		return fail("%v", err)
	}
	sum.Report = sp.Title
	if o.list {
		fmt.Fprint(stdout, listing(sp, look))
		return exitOK
	}

	params := pg.Params{Host: o.host, Port: o.port, Database: o.db, User: o.user, SSLMode: o.sslmode,
		ReadOnly: true, StatementTimeout: time.Duration(o.timeout) * time.Second, AppName: "QNReporter"}
	resolved, err := params.Resolved()
	if err != nil {
		return fail("%v", err)
	}
	where := resolved.Host
	if where == "" || strings.HasPrefix(where, "/") {
		where = "local"
	}
	sum.Host, sum.DB = where, resolved.Database
	now, _ := time.Parse(time.RFC3339, sum.Generated)
	path := outName(o.out, sp.Title, resolved, now)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	sess, err := open(cctx, params)
	cancel()
	if err != nil {
		return fail("cannot connect to %s: %v", resolved.Label(), err)
	}
	defer sess.Close(context.Background())

	meta := report.Meta{Connection: resolved.Redacted(), Generated: now, ReporterVersion: version, Reporter: "QNReporter"}
	rep := report.Run(ctx, sess, report.Build(sp, look), meta, nil)
	if ctx.Err() != nil {
		return fail("stopped; no report written")
	}
	if err := report.WriteFile(path, rep); err != nil {
		return fail("writing the report: %v", err)
	}
	sum.fill(rep)
	sum.HTML = path
	fmt.Fprintln(screen, summary(rep, where+"/"+resolved.Database, path))
	return exitCode(rep)
}
