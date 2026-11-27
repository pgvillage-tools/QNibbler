package querylib

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sample = `[
  {"name": "Main", "children": [
    {"name": "A", "sql": "select 1", "graph": "bar", "labelcol": 0, "valcol": 1, "query_id": "M-1", "type": "t"},
    {"name": "B", "sql": "select 2"}
  ]},
  {"name": "Other", "children": [{"name": "C", "sql": "select 3"}]}
]`

func load(t *testing.T) (*Library, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "queries.json")
	if err := os.WriteFile(p, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return l, p
}

func names(nodes []*Node) string {
	var s []string
	for _, n := range nodes {
		s = append(s, n.Name)
	}
	return strings.Join(s, ",")
}

func TestEditAndSave(t *testing.T) {
	l, p := load(t)
	main, other := l.Get("Main"), l.Get("Other")
	a := l.Get("Main\x1fA")

	// add a query after A, an empty folder at the top
	q := NewQuery("New", "select now()")
	if err := l.Add(main, q, a); err != nil {
		t.Fatal(err)
	}
	if names(main.Children) != "A,New,B" || l.Get("Main\x1fNew") != q {
		t.Fatalf("add: %s", names(main.Children))
	}
	if err := l.Add(main, NewQuery("B", "x"), nil); err == nil {
		t.Fatal("duplicate name accepted")
	}
	f := NewFolder("Empty")
	if err := l.Add(nil, f, nil); err != nil || !l.IsBranch("Empty") {
		t.Fatalf("folder: %v", err)
	}

	// update: rename and move B to Other
	b := l.Get("Main\x1fB")
	if err := l.Update(b, other, Node{Name: "B2", SQL: "select 22", GraphType: "pie", ValCol: 1}); err != nil {
		t.Fatal(err)
	}
	if l.Get("Other\x1fB2") != b || names(main.Children) != "A,New" || l.Parent(b) != other {
		t.Fatalf("update/move failed: %s / %s", names(main.Children), names(other.Children))
	}
	if err := l.Update(main, main, Node{Name: "Main"}); err == nil {
		t.Fatal("folder moved into itself")
	}

	// move up/down
	if !l.Move(q, -1) || names(main.Children) != "New,A" || l.Move(q, -1) {
		t.Fatalf("move: %s", names(main.Children))
	}
	if c := CountQueries(main); c != 2 {
		t.Fatalf("count %d", c)
	}

	// editing a query from QNibble 1 keeps its old query_id
	if err := l.Update(a, main, Node{Name: "A", SQL: "select 1", Type: "t", GraphType: "bar", ValCol: 1}); err != nil || a.QueryID != "M-1" {
		t.Fatalf("query_id lost on edit: %v %q", err, a.QueryID)
	}

	// save, with backup of the original
	if err := l.Save(false); err != nil {
		t.Fatal(err)
	}
	if bak, _ := os.ReadFile(p + ".bak"); string(bak) != sample {
		t.Fatal("backup is not the original file")
	}
	l2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if names(l2.Roots) != "Main,Other,Empty" || !l2.IsBranch("Empty") || len(l2.Get("Empty").Children) != 0 {
		t.Fatalf("reload roots: %s", names(l2.Roots))
	}
	if n := l2.Get("Main\x1fA"); n.QueryID != "M-1" || n.Type != "t" || n.Graph() != "bar" || n.ValCol != 1 {
		t.Fatalf("fields lost: %+v", n)
	}
	if n := l2.Get("Other\x1fB2"); n == nil || n.SQL != "select 22" || n.Graph() != "pie" {
		t.Fatalf("moved query lost: %+v", n)
	}

	// delete a folder with its queries
	l.Delete(other)
	if l.Get("Other") != nil || l.Count() != 2 {
		t.Fatal("delete")
	}

	// someone else changes the file: refused without force
	time.Sleep(20 * time.Millisecond)
	future := time.Now().Add(time.Minute)
	os.Chtimes(p, future, future)
	if err := l.Save(false); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("want ErrChangedOnDisk, got %v", err)
	}
	if err := l.Save(true); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltinNotEditable(t *testing.T) {
	l := Starter()
	if l.Editable() || !errors.Is(l.Save(false), ErrBuiltin) {
		t.Fatal("starter must not be editable")
	}
	p := filepath.Join(t.TempDir(), "mine.json")
	if err := l.SaveAs(p); err != nil || !l.Editable() || l.Source != p {
		t.Fatalf("SaveAs: %v", err)
	}
	l2, err := Load(p)
	if err != nil || l2.Count() != Starter().Count() {
		t.Fatalf("saved starter: %v", err)
	}
}

func TestChangedOnDisk(t *testing.T) {
	l, p := load(t)
	if l.ChangedOnDisk() {
		t.Fatal("fresh load reported as changed")
	}
	later := time.Now().Add(time.Minute)
	os.Chtimes(p, later, later)
	if !l.ChangedOnDisk() || !l.DiskModTime().Equal(later.Truncate(time.Second)) && l.DiskModTime().IsZero() {
		t.Fatal("external change not seen")
	}
	if err := l.Save(true); err != nil || l.ChangedOnDisk() {
		t.Fatalf("after own save: %v", err)
	}
	if Starter().ChangedOnDisk() {
		t.Fatal("built-in library has no file")
	}
}

func TestDetailRoundTrip(t *testing.T) {
	l, p := load(t)
	a := l.Get("Main\x1fA")
	upd := *a
	upd.Detail = &Node{Name: "Rows of {x}", SQL: "select * from t where x = {x}"}
	if err := l.Update(a, l.Parent(a), upd); err != nil || !a.HasDetail() {
		t.Fatalf("update: %v", err)
	}
	if err := l.Save(false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), `"detail": {`) {
		t.Fatalf("detail not written:\n%s", data)
	}
	l2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	d := l2.Get("Main\x1fA").Detail
	if d == nil || d.Name != "Rows of {x}" || d.SQL != "select * from t where x = {x}" || d.ID() != "" {
		t.Fatalf("detail after reload: %+v", d)
	}
	if l2.Get("Main\x1fA\x1fRows of {x}") != nil {
		t.Fatal("a detail must not appear in the tree")
	}
	// removing the detail
	upd = *l2.Get("Main\x1fA")
	upd.Detail = nil
	l2.Update(l2.Get("Main\x1fA"), l2.Get("Main"), upd)
	if l2.Get("Main\x1fA").HasDetail() {
		t.Fatal("detail not removed")
	}
}
