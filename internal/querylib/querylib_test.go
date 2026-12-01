package querylib

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStarterLoads(t *testing.T) {
	l := Starter()
	if len(l.Warnings) > 0 {
		t.Fatalf("starter warnings: %v", l.Warnings)
	}
	if l.Count() < 25 {
		t.Fatalf("starter has only %d queries", l.Count())
	}
	for _, id := range l.ChildIDs("") {
		if !l.IsBranch(id) {
			t.Errorf("root %q should be a folder", id)
		}
		for _, cid := range l.ChildIDs(id) {
			n := l.Get(cid)
			if n.Graph() != "" && n.ValCol == n.LabCol {
				t.Errorf("%s: label and value column are the same", l.Path(n))
			}
		}
	}
}

func TestOldFormat(t *testing.T) {
	// QNibble 1 format, including duplicate names and a name with a slash
	data := `[
	  {"name": "Main", "children": [
	    {"name": "Sizes", "sql": "select 1", "type": "q", "query_id": "Q1", "graph": "pie", "valcol": 1, "labelcol": 0},
	    {"name": "Sizes", "sql": "select 2"},
	    {"name": "a/b", "sql": "select pg_size_pretty(1)"},
	    {"name": "Empty"}
	  ]},
	  {"name": "Other", "children": [{"name": "Vacuum", "sql": "select * from pg_stat_user_tables", "graph": "donut"}]}
	]`
	l, err := Parse([]byte(data), "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Warnings) != 3 { // duplicate, no SQL, unknown graph
		t.Fatalf("warnings: %v", l.Warnings)
	}
	kids := l.ChildIDs("Main")
	if len(kids) != 4 || l.Get(kids[1]).Name != "Sizes (2)" || l.Get(kids[2]).Name != "a/b" {
		t.Fatalf("children: %v", kids)
	}
	if n := l.Get(kids[0]); n.Graph() != "pie" || n.ValCol != 1 || n.QueryID != "Q1" {
		t.Fatalf("fields lost: %+v", n)
	}
	if l.Path(l.Get(kids[2])) != "Main / a/b" {
		t.Fatalf("path %q", l.Path(l.Get(kids[2])))
	}
	if got := l.ChildIDs("Nope"); got != nil {
		t.Fatalf("unknown folder: %v", got)
	}
}

func TestBadJSONHasLine(t *testing.T) {
	_, err := Parse([]byte("[\n {\"name\": \"x\",\n  \"sql\": }\n]"), "f.json")
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("want line number, got %v", err)
	}
}

func TestSingleObject(t *testing.T) {
	l, err := Parse([]byte(`{"name":"Root","children":[{"name":"q","sql":"select 1"}]}`), "x")
	if err != nil || len(l.Roots) != 1 || l.Count() != 1 {
		t.Fatalf("%v %v", l, err)
	}
}

func TestFind(t *testing.T) {
	l := Starter()
	n := l.Find("Activity / Idle in transaction")
	if n == nil || n.Name != "Idle in transaction" || n.IsFolder() {
		t.Fatalf("Find: %v", n)
	}
	if l.Find(" Activity/Idle in transaction ") != n {
		t.Error("spaces around the parts should not matter")
	}
	if l.Find("Activity / nope") != nil || l.Find("") != nil {
		t.Error("unknown paths must give nil")
	}
}

func TestLocate(t *testing.T) {
	l := Starter()
	if n := l.Locate("Somewhere else / idle IN transaction"); n == nil || n.Name != "Idle in transaction" {
		t.Errorf("by name: %v", n)
	}
	if l.Locate("Activity") != nil {
		t.Error("a folder is not a query")
	}
	if l.Locate("Nowhere / nothing") != nil {
		t.Error("unknown name must give nil")
	}
}

func TestHeatmapRoundTrip(t *testing.T) {
	n := &Node{Name: "h", SQL: "select 1", GraphType: "heatmap", LabCol: 0, ColCol: 1, ValCol: 2, Color: "green"}
	b, err := n.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Node
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Graph() != "heatmap" || back.ColCol != 1 || back.ValCol != 2 || back.Color != "green" {
		t.Errorf("heatmap lost in the file: %s", b)
	}
	if !strings.Contains(string(b), `"colcol":1`) {
		t.Errorf("colcol not written: %s", b)
	}
	l := Starter()
	if h := l.Find("QNibbler demo / Random week as a heatmap"); h == nil || h.Graph() != "heatmap" || h.ColCol != 1 {
		t.Error("built-in heatmap query")
	}
}
