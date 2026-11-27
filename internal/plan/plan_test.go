package plan

import (
	"os"
	"strings"
	"testing"
)

func load(t *testing.T, name string) *Plan {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEstimate(t *testing.T) {
	p := load(t, "estimate.json")
	if p.Analyzed || p.Root.Type != "Sort" || len(p.Rows()) < 4 {
		t.Fatalf("plan: analyzed=%v root=%s rows=%d", p.Analyzed, p.Root.Type, len(p.Rows()))
	}
	sum := 0.0
	for _, r := range p.Rows() {
		sum += r.Node.Share
	}
	if sum < 0.95 || sum > 1.05 {
		t.Errorf("shares add up to %.2f", sum)
	}
	if !strings.Contains(p.Summary(), "not executed") {
		t.Error(p.Summary())
	}
}

func TestAnalyzeFindings(t *testing.T) {
	p := load(t, "analyze.json")
	if !p.Analyzed || p.Execution <= 0 {
		t.Fatal("not analyzed")
	}
	all := ""
	for _, f := range p.Findings() {
		all += f.Text + "\n"
	}
	// orders got 50,000 'odd' rows after ANALYZE: the estimate is far off,
	// and the seq scan throws most rows away
	for _, want := range []string{"estimated", "Seq Scan on orders reads"} {
		if !strings.Contains(all, want) {
			t.Errorf("no finding with %q in:\n%s", want, all)
		}
	}
}

func TestSortOnDisk(t *testing.T) {
	p := load(t, "sortdisk.json")
	found := false
	for _, f := range p.Findings() {
		if strings.Contains(f.Text, "spilled to disk") {
			found = true
		}
	}
	if !found {
		t.Error("the disk sort was not found")
	}
	if !strings.Contains(p.Text(), "Execution Time") {
		t.Error("text plan")
	}
}

func TestParseErrors(t *testing.T) {
	for _, s := range []string{"", "[]", "QUERY PLAN", `[{"x":1}]`} {
		if _, err := Parse(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestDump(t *testing.T) {
	if os.Getenv("DUMP") == "" {
		t.Skip()
	}
	for _, f := range []string{"estimate.json", "analyze.json", "sortdisk.json", "nested.json"} {
		p := load(t, f)
		t.Logf("=== %s: %s", f, p.Summary())
		for _, r := range p.Rows() {
			t.Logf("%s%-50s %5.1f%%  %s", strings.Repeat("  ", r.Depth), r.Node.Label(), r.Node.Share*100, r.Node.RowsText(p.Analyzed))
		}
		for _, x := range p.Findings() {
			t.Logf("  [warn=%v] %s", x.Warn, x.Text)
		}
	}
}

func TestNoAdviceForCheapCatalogScans(t *testing.T) {
	js := `[{"Plan": {"Node Type": "Hash Join", "Total Cost": 61, "Plan Rows": 1, "Plans": [
	  {"Node Type": "Seq Scan", "Relation Name": "pg_class", "Schema": "pg_catalog", "Alias": "i",
	   "Total Cost": 43.3, "Plan Rows": 5, "Filter": "(pg_stat_get_numscans(i.oid) = 0)"}]}}]`
	p, err := Parse(js)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Findings() {
		if f.Warn {
			t.Errorf("unexpected warning: %s", f.Text)
		}
	}
	// the estimate test plan still warns about the big scan on orders
	if fs := load(t, "estimate.json").Findings(); len(fs) == 0 || !fs[0].Warn {
		t.Errorf("estimate.json: %v", fs)
	}
}

func TestAdvice(t *testing.T) {
	byText := func(p *Plan, part string) *Finding {
		for _, f := range p.Findings() {
			if strings.Contains(f.Text, part) {
				f := f
				return &f
			}
		}
		t.Fatalf("no finding with %q", part)
		return nil
	}
	a := load(t, "analyze.json")
	scan := byText(a, "throws away")
	if scan.Advice.Suggest != "CREATE INDEX ON public.orders (status);" || len(scan.Advice.Looks) == 0 {
		t.Errorf("seq scan advice: %+v", scan.Advice)
	}
	est := byText(a, "estimated 1 rows")
	if est.Advice.Suggest != "ANALYZE public.orders;" {
		t.Errorf("estimate advice: %+v", est.Advice)
	}
	n := load(t, "nested.json")
	if s := byText(n, "throws away").Advice.Suggest; s != "CREATE INDEX ON public.orders (amount);" && s != "CREATE INDEX ON orders (amount);" {
		t.Errorf("nested advice: %q", s)
	}
	d := load(t, "sortdisk.json")
	if s := byText(d, "spilled").Advice.Suggest; !strings.HasPrefix(s, "SET work_mem = '16MB'") {
		t.Errorf("spill advice: %q", s)
	}
	for _, l := range scan.Advice.Looks {
		if !strings.Contains(l.SQL, "'public.orders'::regclass") {
			t.Errorf("look query: %s", l.SQL)
		}
	}
}

func TestFilterColumns(t *testing.T) {
	n := &Node{Relation: "t", Alias: "x", Conditions: []string{
		`Filter: ((x.status = 'a'::text) AND (lower(x.name) ~~ 'b%'::text) AND (x."Big Col" > 5) AND (other.id = x.ref) AND (created IS NOT NULL))`}}
	got := strings.Join(n.filterColumns("Filter"), ",")
	if got != "status,Big Col,ref,created" {
		t.Errorf("columns: %s", got)
	}
}
