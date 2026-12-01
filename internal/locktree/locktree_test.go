package locktree

import (
	"os"
	"strings"
	"testing"

	"QNibbler/internal/resultset"
)

// load reads psql -A output (header, rows separated by |, "(n rows)").
func load(t *testing.T, name string) *resultset.Result {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	r := &resultset.Result{Columns: strings.Split(lines[0], "|")}
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, "(") {
			continue
		}
		cells := strings.Split(l, "|")
		vals := make([]*string, len(r.Columns))
		for i := range vals {
			if i < len(cells) && cells[i] != "" {
				v := cells[i]
				vals[i] = &v
			}
		}
		r.AddRow(vals)
	}
	return r
}

func TestChain(t *testing.T) {
	tr, err := Parse(load(t, "chain.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// holder 205 blocks 209 and 213; 213 also waits for 209; 217 waits for 213
	if len(tr.Roots) != 1 || tr.Roots[0] != 205 {
		t.Fatalf("roots %v", tr.Roots)
	}
	if got := tr.HeldUp(205); got != 3 {
		t.Errorf("205 holds up %d, want 3", got)
	}
	if kids := tr.Children[205]; len(kids) != 2 || kids[0] != 209 {
		t.Errorf("children of 205: %v (longest wait first)", kids)
	}
	if kids := tr.Children[213]; len(kids) != 1 || kids[0] != 217 {
		t.Errorf("children of 213: %v", kids)
	}
	if len(tr.Deadlock) != 0 {
		t.Errorf("no deadlock here: %v", tr.Deadlock)
	}
	if s := tr.Summary(); !strings.HasPrefix(s, "1 root cause · 3 sessions waiting · longest wait 4 s") {
		t.Errorf("summary %q", s)
	}
	if l := tr.Label(205, true); !strings.Contains(l, "holder") || !strings.Contains(l, "blocks 3 sessions") {
		t.Errorf("root label %q", l)
	}
	if l := tr.Label(209, false); !strings.Contains(l, "a row that another transaction changed") {
		t.Errorf("waiter label %q", l)
	}
	if l := tr.Label(217, false); !strings.Contains(l, "read access to table lt") {
		t.Errorf("waiter label %q", l)
	}
	if d := tr.Detail(213); !strings.Contains(d, "Blocked by: pid 209, pid 205") || !strings.Contains(d, "Blocks: 1 session") {
		t.Errorf("detail %q", d)
	}
}

func TestDeadlockAndEmpty(t *testing.T) {
	s := func(v string) *string { return &v }
	r := &resultset.Result{Columns: []string{"pid", "usename", "state", "query_secs", "query", "blocked_by", "waits_for"}}
	r.AddRow([]*string{s("10"), s("a"), s("active"), s("2"), s("update x"), s("{20}"), s("ShareLock on transactionid")})
	r.AddRow([]*string{s("20"), s("b"), s("active"), s("1"), s("update y"), s("{10}"), s("ShareLock on transactionid")})
	tr, err := Parse(r)
	if err != nil {
		t.Fatal(err)
	}
	if !tr.Deadlock[10] || !tr.Deadlock[20] || len(tr.Roots) != 1 || tr.Roots[0] != 10 {
		t.Errorf("deadlock %v roots %v", tr.Deadlock, tr.Roots)
	}
	if !strings.Contains(tr.Summary(), "deadlock") || !strings.Contains(tr.Label(20, false), "deadlock") {
		t.Errorf("summary %q label %q", tr.Summary(), tr.Label(20, false))
	}
	empty, _ := Parse(&resultset.Result{Columns: r.Columns})
	if empty.Summary() != "No session is waiting for a lock" {
		t.Errorf("empty: %q", empty.Summary())
	}
}

func TestLockWords(t *testing.T) {
	for in, want := range map[string]string{
		"ShareLock on transactionid":                   "a row that another transaction changed",
		"AccessExclusiveLock on relation of public.lt": "sole access to table public.lt",
		"ExclusiveLock on tuple of t":                  "its turn for a row of t (another session waits for it first)",
		"ShareUpdateExclusiveLock on relation of t":    "a ShareUpdateExclusiveLock on table t",
		"ShareLock on something":                       "ShareLock on something",
		"ExclusiveLock on advisory":                    "an advisory lock",
	} {
		if got := Lock(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
