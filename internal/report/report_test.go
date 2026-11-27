package report

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
)

func sp(s string) *string { return &s }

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

func TestDefaultChecksParse(t *testing.T) {
	d := DefaultDefinition()
	if d.CheckCount() < 30 {
		t.Fatalf("only %d checks", d.CheckCount())
	}
}

func f(v float64) *float64 { return &v }
func s(v string) *string   { return &v }

func TestEvaluate(t *testing.T) {
	r := &resultset.Result{Columns: []string{"db", "pct"}}
	r.AddRow([]*string{sp("a"), sp("99.5")})
	r.AddRow([]*string{sp("b"), sp("80")})
	r.AddRow([]*string{sp("c"), nil})
	st, why := Evaluate(&Rule{Col: 1, WarnBelow: f(99), CritBelow: f(90)}, r)
	if st != Crit || !strings.Contains(why, "b: pct = 80") {
		t.Fatalf("got %v %q", st, why)
	}
	if st, _ := Evaluate(&Rule{Col: 1, WarnBelow: f(50)}, r); st != OK {
		t.Fatalf("want OK, got %v", st)
	}
	if st, _ := Evaluate(&Rule{Col: 0, WarnEquals: s("B")}, r); st != Warn {
		t.Fatalf("equals: %v", st)
	}
	if st, _ := Evaluate(&Rule{WarnIfRows: true}, r); st != Warn {
		t.Fatal("rows rule")
	}
	if st, _ := Evaluate(&Rule{WarnIfRows: true}, &resultset.Result{Columns: []string{"x"}}); st != OK {
		t.Fatal("no rows should be OK")
	}
	two := 2
	if st, _ := Evaluate(&Rule{WarnAboveRows: &two}, r); st != Warn {
		t.Fatal("above rows")
	}
	if st, _ := Evaluate(&Rule{Col: 7, WarnAbove: f(1)}, r); st != Error {
		t.Fatal("bad column should be an error")
	}
	b := &resultset.Result{Columns: []string{"slot", "active"}}
	b.AddRow([]*string{sp("old"), sp("false")})
	if st, _ := Evaluate(&Rule{Col: 1, WarnEquals: s("f")}, b); st != Warn {
		t.Fatal("t/f rule must match true/false values")
	}
	if st, _ := Evaluate(&Rule{Col: 1, WarnEquals: s("true")}, b); st != OK {
		t.Fatal("false is not true")
	}
	if st, _ := Evaluate(nil, r); st != Info {
		t.Fatal("no rule is info")
	}
}

func TestRunAndHTML(t *testing.T) {
	db := &fakeDB{}
	var steps int
	rep := Run(context.Background(), db, DefaultDefinition(), Meta{Connection: "host='x' password=********", ReporterVersion: "2.0.0"},
		func(done, total int, title string) { steps++ })
	if rep.ServerVersion != "17.2" || rep.VersionNum != 170002 {
		t.Fatalf("version %q %d", rep.ServerVersion, rep.VersionNum)
	}
	if rep.Count(Crit) < 1 || rep.Count(Skipped) != 1 || rep.Count(Error) != 1 || rep.Overall() != Crit {
		t.Fatalf("counts crit=%d skipped=%d error=%d", rep.Count(Crit), rep.Count(Skipped), rep.Count(Error))
	}
	if f := rep.Findings(); len(f) == 0 || f[0].Status != Crit {
		t.Fatal("findings should start with critical")
	}
	var b bytes.Buffer
	if err := rep.WriteHTML(&b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"<svg", "Health summary", "&lt;script&gt;alert(1)&lt;/script&gt;", "PostgreSQL 17.2",
		"not allowed for this user", "class=\"null\"", "Show only findings"} {
		if !strings.Contains(out, want) {
			t.Errorf("report misses %q", want)
		}
	}
	if strings.Contains(out, "<script>alert(1)") {
		t.Error("database value not escaped")
	}
	if steps != DefaultDefinition().CheckCount()+1 {
		t.Errorf("progress called %d times", steps)
	}
	// write via file; also keep a copy for looking at (QNIBBLE_SAMPLE=path)
	p := filepath.Join(t.TempDir(), "r.html")
	if err := WriteFile(p, rep); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("QNIBBLE_SAMPLE"); out != "" {
		_ = WriteFile(out, rep)
	}
}

func TestCancelledRunSkipsRest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	db := &fakeDB{}
	rep := Run(ctx, db, DefaultDefinition(), Meta{}, nil)
	if db.calls != 1 || rep.Count(Skipped) != DefaultDefinition().CheckCount() {
		t.Fatalf("calls=%d skipped=%d", db.calls, rep.Count(Skipped))
	}
}

func TestParseDefinitionErrors(t *testing.T) {
	for _, bad := range []string{`{}`, `{"groups":[{"title":""}]}`, `{"groups":[{"title":"g","checks":[{"title":"c"}]}]}`,
		`{"groups":[{"title":"g","checks":[{"title":"c","sql":"select 1","chart":{"type":"donut"}}]}]}`} {
		if _, err := ParseDefinition([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	d, err := ParseDefinition([]byte(`{"groups":[{"title":"My Group!","checks":[{"title":"c","sql":"select 1"}]},{"title":"My group","checks":[]}]}`))
	if err != nil || d.Groups[0].ID != "my_group" || d.Groups[1].ID != "my_group_" {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestSeeNamesStarterQueries(t *testing.T) {
	lib := querylib.Starter()
	n := 0
	for _, g := range DefaultDefinition().Groups {
		for _, c := range g.Checks {
			if c.See == "" {
				continue
			}
			n++
			if lib.Find(c.See) == nil {
				t.Errorf("check %q: see %q is not in the starter library", c.Title, c.See)
			}
		}
	}
	if n < 10 {
		t.Errorf("only %d checks name a query to look at", n)
	}
}
