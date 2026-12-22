// Package querylib loads the query tree: a JSON file with folders and queries.
// The format is the one of QNibble 1 with optional extra fields, inside an
// object that remembers the highest internal query number handed out:
//
//	{ "next_id": 1001, "queries": [
//	  { "name": "Folder", "children": [
//	      { "name": "Connections per state",
//	        "sql": "select state, count(*) from pg_stat_activity group by 1",
//	        "description": "Shown above the SQL",
//	        "graph": "pie", "labelcol": 0, "valcol": 1,
//	        "query_id": 1000,
//	        "type": "free text" }
//	  ]}
//	]}
//
// A plain list (the QNibble 1 form) is read too. graph is none, pie, bar,
// line or heatmap; labelcol and valcol are column numbers counted from 0.
//
// query_id is an internal number, never shown to the user: reports refer to
// queries by it. Built-in queries have fixed numbers 1–999; own queries get
// numbers from 1000. A number never changes and is never handed out twice
// (next_id); loading fills in missing numbers and repairs duplicates and the
// text ids of QNibble 1, written on the next save. Without a query file QNibbler uses the built-in starter
// library (starter.json) until the first change, which saves it as the
// query file in the data folder.
package querylib

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"QNibbler/internal/status"
)

//go:embed starter.json
var starterJSON []byte

// StarterJSON is the built-in library, to save as a file to start from.
func StarterJSON() []byte { return starterJSON }

// Node is a folder (with children) or a query (with SQL).
type Node struct {
	Name        string `json:"name"`
	SQL         string `json:"sql,omitempty"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	QueryID     int    `json:"query_id,omitempty"` // internal number (see the package comment); never shown
	GraphType   string `json:"graph,omitempty"`
	ValCol      int    `json:"valcol,omitempty"`
	LabCol      int    `json:"labelcol,omitempty"`
	ColCol      int    `json:"colcol,omitempty"` // heatmap: the column of the heatmap columns (LabCol gives its rows)
	// HeatLayout "wide": the result already is the grid; LabCol gives the
	// rows and every number column is a heatmap column (ColCol and ValCol
	// are not used). Empty: the long form (rows, columns, value).
	HeatLayout string `json:"heat_layout,omitempty"`
	Color      string `json:"color,omitempty"` // bar, line, heatmap: a palette colour name; empty is blue
	// Status is the traffic light of the result (warn / critical); reports,
	// the Advisor and the main window use it.
	Status *status.Rule `json:"status,omitempty"`
	// MinVersion: the query needs at least this server_version_num (e.g. 150000).
	MinVersion int `json:"min_version,omitempty"`
	// See is the internal number of a broader query to look further.
	See      int     `json:"see,omitempty"`
	Children []*Node `json:"children,omitempty"`
	// Detail runs when a row of this query's result is clicked; {column}
	// in its SQL and name takes the value of that row (see internal/params).
	Detail *Node `json:"detail,omitempty"`

	id string
}

// HasDetail reports whether the query has a detail query with SQL.
func (n *Node) HasDetail() bool {
	return n != nil && n.Detail != nil && strings.TrimSpace(n.Detail.SQL) != ""
}

// ID is the node's unique key in the tree.
func (n *Node) ID() string { return n.id }

// IsFolder: a node with a children list is a folder (even an empty one, or
// one with SQL, as QNibble 1 allowed).
func (n *Node) IsFolder() bool { return n.Children != nil }

// MarshalJSON writes the node as in the file; an empty folder keeps
// "children": [] so it stays a folder.
func (n *Node) MarshalJSON() ([]byte, error) {
	type plain struct {
		Name        string       `json:"name"`
		QueryID     int          `json:"query_id,omitempty"`
		Type        string       `json:"type,omitempty"`
		Description string       `json:"description,omitempty"`
		GraphType   string       `json:"graph,omitempty"`
		LabCol      int          `json:"labelcol,omitempty"`
		ValCol      int          `json:"valcol,omitempty"`
		ColCol      int          `json:"colcol,omitempty"`
		HeatLayout  string       `json:"heat_layout,omitempty"`
		Color       string       `json:"color,omitempty"`
		Status      *status.Rule `json:"status,omitempty"`
		MinVersion  int          `json:"min_version,omitempty"`
		See         int          `json:"see,omitempty"`
		SQL         string       `json:"sql,omitempty"`
		Detail      *Node        `json:"detail,omitempty"`
		Children    *[]*Node     `json:"children,omitempty"`
	}
	p := plain{Name: n.Name, QueryID: n.QueryID, Type: n.Type, Description: strings.TrimSpace(n.Description),
		GraphType: n.GraphType, LabCol: n.LabCol, ValCol: n.ValCol, ColCol: n.ColCol, Color: n.Color,
		Status: n.Status, MinVersion: n.MinVersion, See: n.See, SQL: n.SQL, Detail: n.Detail}
	if n.WideHeat() {
		p.HeatLayout = HeatWide // written only for a heatmap, and always as "wide"
	}
	if n.Children != nil {
		p.Children = &n.Children
	}
	return json.Marshal(p)
}

// UnmarshalJSON reads a node; query_id may be a number, or text as in QNibble
// 1 files ("M-1"): text that is not a number gives 0, so the query gets a new
// number.
func (n *Node) UnmarshalJSON(data []byte) error {
	type alias Node
	aux := struct {
		*alias
		QueryID json.RawMessage `json:"query_id,omitempty"`
	}{alias: (*alias)(n)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	// a description of only spaces, tabs or empty lines (e.g. a Tab typed in
	// the field by an earlier version) is no description
	n.Description = strings.TrimSpace(n.Description)
	n.QueryID = 0
	if raw := strings.TrimSpace(string(aux.QueryID)); raw != "" && raw != "null" {
		var num json.Number
		if err := json.Unmarshal(aux.QueryID, &num); err == nil {
			if v, err := num.Int64(); err == nil && v > 0 && v < 1<<31 {
				n.QueryID = int(v)
			}
		} else {
			var text string
			if json.Unmarshal(aux.QueryID, &text) == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && v > 0 {
					n.QueryID = v
				}
			}
		}
	}
	return nil
}

// WideHeat reports whether the query's chart is a heatmap in the wide form.
func (n *Node) WideHeat() bool {
	return n.Graph() == "heatmap" && strings.EqualFold(strings.TrimSpace(n.HeatLayout), HeatWide)
}

// HeatWide is the HeatLayout of the wide form.
const HeatWide = "wide"

// Graph is the normalised chart type: "", "pie", "bar", "line" or "heatmap".
func (n *Node) Graph() string {
	switch g := strings.ToLower(strings.TrimSpace(n.GraphType)); g {
	case "pie", "bar", "line", "heatmap":
		return g
	}
	return ""
}

// Path is the node's place in the tree, e.g. "Activity / Connections per state".
func (l *Library) Path(n *Node) string {
	parts := strings.Split(n.id, sep)
	return strings.Join(parts, " / ")
}

// Find gives the node at a path such as "Activity / Idle in transaction"
// (nil if the library has no such node).
func (l *Library) Find(path string) *Node {
	var parts []string
	for _, p := range strings.Split(path, "/") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return l.Get(strings.Join(parts, sep))
}

// FindByName gives the first query (not folder) with this name anywhere in
// the tree, ignoring case (nil if none): for a query that was moved.
func (l *Library) FindByName(name string) *Node {
	name = strings.TrimSpace(name)
	if l == nil || name == "" {
		return nil
	}
	var found *Node
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			if found != nil {
				return
			}
			if !n.IsFolder() && strings.EqualFold(n.Name, name) {
				found = n
				return
			}
			walk(n.Children)
		}
	}
	walk(l.Roots)
	return found
}

// Locate finds a query by its path, or else by its name anywhere in the tree.
func (l *Library) Locate(path string) *Node {
	if n := l.Find(path); n != nil && !n.IsFolder() {
		return n
	}
	parts := strings.Split(path, "/")
	return l.FindByName(parts[len(parts)-1])
}

// sep separates the names in an ID; a control character never appears in a name.
const sep = "\x1f"

// Library is a loaded query tree.
type Library struct {
	Roots    []*Node
	Source   string   // file name, or "built-in starter library"
	Warnings []string // problems that did not stop loading
	index    map[string]*Node
	parent   map[string]string

	// NextID is the next internal number to hand out (own libraries: from 1000).
	NextID     int
	builtin    bool // the built-in library: numbers 1–999
	renumbered int  // queries that got a new number when loading

	path     string    // the file it was loaded from or saved to ("" = built in)
	modTime  time.Time // of that file when it was loaded or last saved
	backedUp bool      // the .bak copy was made in this session
}

// BuiltinSource names the starter library.
const BuiltinSource = "built-in starter library"

// NoFileSource names the user's library before it has a file: empty, with the
// built-in queries shown beside it in the read-only Built-in branch.
const NoFileSource = "no query file yet"

// Empty returns the user's library before its first query or folder: no
// queries, no file. Its first change is saved with SaveAs as a file that holds
// only what the user added; the built-in queries are never copied into it.
func Empty() *Library {
	l := &Library{Roots: []*Node{}, Source: NoFileSource}
	l.reindex()
	l.number()
	return l
}

// Starter returns the built-in library.
func Starter() *Library {
	l, err := Parse(starterJSON, BuiltinSource)
	if err != nil {
		panic("starter.json is broken: " + err.Error()) // caught by the tests
	}
	return l
}

// Load reads a query file; an empty path gives the starter library.
func Load(path string) (*Library, error) {
	if strings.TrimSpace(path) == "" {
		return Starter(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("query file: %w", err)
	}
	l, err := Parse(data, path)
	if err != nil {
		return nil, err
	}
	l.path = path
	if fi, err := os.Stat(path); err == nil {
		l.modTime = fi.ModTime()
	}
	return l, nil
}

// Parse reads a library from JSON: {"next_id": …, "queries": [ … ]}, or a
// plain list of folders and queries, or a single folder.
func Parse(data []byte, source string) (*Library, error) {
	var roots []*Node
	next := 0
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(data, &probe); err != nil {
			return nil, fmt.Errorf("%s: %w", source, jsonErr(data, err))
		}
		if q, ok := probe["queries"]; ok {
			if err := json.Unmarshal(q, &roots); err != nil {
				return nil, fmt.Errorf("%s: %w", source, jsonErr(data, err))
			}
			if raw, ok := probe["next_id"]; ok {
				_ = json.Unmarshal(raw, &next)
			}
		} else {
			var one Node
			if err := json.Unmarshal(data, &one); err != nil {
				return nil, fmt.Errorf("%s: %w", source, jsonErr(data, err))
			}
			roots = []*Node{&one}
		}
	} else if err := json.Unmarshal(data, &roots); err != nil {
		return nil, fmt.Errorf("%s: %w", source, jsonErr(data, err))
	}
	l := &Library{Roots: roots, Source: source, NextID: next, builtin: source == BuiltinSource}
	l.reindex()
	l.renumbered = l.number()
	return l, nil
}

// Renumbered is how many queries got a new internal number when loading (it
// is written on the next save).
func (l *Library) Renumbered() int { return l.renumbered }

// idRange is the range of internal numbers of this library.
func (l *Library) idRange() (lo, hi int) {
	if l.builtin {
		return 1, 999
	}
	return 1000, 1<<31 - 1
}

// queries lists every query (not folders, not details) in tree order.
func (l *Library) queries() []*Node {
	var out []*Node
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			if n.IsFolder() {
				walk(n.Children)
			} else {
				out = append(out, n)
			}
		}
	}
	walk(l.Roots)
	return out
}

// number gives every query a valid, unique internal number: a missing one, one
// outside the library's range, or the second of a duplicate gets the next
// free number. It gives the count of queries that got a new number.
func (l *Library) number() int {
	lo, hi := l.idRange()
	seen := map[int]bool{}
	var todo []*Node
	dups := 0
	for _, n := range l.queries() {
		id := n.QueryID
		switch {
		case id >= lo && id <= hi && !seen[id]:
			seen[id] = true
		default:
			if id >= lo && id <= hi {
				dups++
			}
			todo = append(todo, n)
		}
	}
	next := max(l.NextID, lo)
	for id := range seen {
		next = max(next, id+1)
	}
	for _, n := range todo {
		n.QueryID = next
		next++
	}
	l.NextID = next
	if dups == 1 {
		l.Warnings = append(l.Warnings, "two queries had the same internal number; one got a new one (written on the next save)")
	} else if dups > 1 {
		l.Warnings = append(l.Warnings, fmt.Sprintf("%d queries had the internal number of another query; they got a new one (written on the next save)", dups))
	}
	return len(todo)
}

// ByNumber finds a query by its internal number (nil if none).
func (l *Library) ByNumber(id int) *Node {
	if l == nil || id <= 0 {
		return nil
	}
	for _, n := range l.queries() {
		if n.QueryID == id {
			return n
		}
	}
	return nil
}

// reindex rebuilds the IDs and lookups after loading or a change.
func (l *Library) reindex() {
	l.index = map[string]*Node{}
	l.parent = map[string]string{}
	l.Warnings = nil
	l.Roots = l.indexAll(l.Roots, "", "")
	if l.Roots == nil {
		l.Roots = []*Node{}
	}
}

// jsonErr adds the line number to a JSON syntax error.
func jsonErr(data []byte, err error) error {
	var off int64 = -1
	switch e := err.(type) {
	case *json.SyntaxError:
		off = e.Offset
	case *json.UnmarshalTypeError:
		off = e.Offset
	}
	if off < 0 || off > int64(len(data)) {
		return err
	}
	line := 1 + strings.Count(string(data[:off]), "\n")
	return fmt.Errorf("line %d: %w", line, err)
}

func (l *Library) indexAll(nodes []*Node, parentID, parentPath string) []*Node {
	if nodes == nil {
		return nil
	}
	seen := map[string]int{}
	out := nodes[:0]
	for _, n := range nodes {
		if n == nil {
			continue
		}
		where := strings.TrimPrefix(parentPath+" / "+n.Name, " / ")
		n.Name = strings.TrimSpace(n.Name)
		if n.Name == "" {
			n.Name = "(unnamed)"
			l.Warnings = append(l.Warnings, fmt.Sprintf("a node under %q has no name", strings.TrimSpace(parentPath)))
		}
		// two nodes with the same name under one parent would get the same ID
		seen[n.Name]++
		if c := seen[n.Name]; c > 1 {
			l.Warnings = append(l.Warnings, fmt.Sprintf("%q appears %d times in the same folder; renamed to %q", where, c, fmt.Sprintf("%s (%d)", n.Name, c)))
			n.Name = fmt.Sprintf("%s (%d)", n.Name, c)
		}
		if parentID == "" {
			n.id = n.Name
		} else {
			n.id = parentID + sep + n.Name
		}
		if !n.IsFolder() && strings.TrimSpace(n.SQL) == "" {
			l.Warnings = append(l.Warnings, fmt.Sprintf("%q has no SQL and no children", where))
		}
		if n.Detail != nil && strings.TrimSpace(n.Detail.SQL) == "" {
			l.Warnings = append(l.Warnings, fmt.Sprintf("%q has a detail without SQL (ignored)", where))
		}
		if g := strings.TrimSpace(n.GraphType); g != "" && n.Graph() == "" && !strings.EqualFold(g, "none") {
			l.Warnings = append(l.Warnings, fmt.Sprintf("%q: unknown graph type %q (use none, pie, bar or line)", where, g))
		}
		l.index[n.id] = n
		l.parent[n.id] = parentID
		n.Children = l.indexAll(n.Children, n.id, where)
		out = append(out, n)
	}
	return out
}

// Get finds a node by ID (nil if unknown).
func (l *Library) Get(id string) *Node {
	if l == nil {
		return nil
	}
	return l.index[id]
}

// IsBranch: the root ("") and folders.
func (l *Library) IsBranch(id string) bool {
	if id == "" {
		return true
	}
	n := l.Get(id)
	return n != nil && n.IsFolder()
}

// Count gives the number of queries (leaves) in the library.
func (l *Library) Count() int {
	c := 0
	for _, n := range l.index {
		if !n.IsFolder() {
			c++
		}
	}
	return c
}

// ChildIDs lists the children of a node ("" = the roots).
func (l *Library) ChildIDs(id string) []string {
	if l == nil {
		return nil
	}
	children := l.Roots
	if id != "" {
		n := l.Get(id)
		if n == nil {
			return nil
		}
		children = n.Children
	}
	ids := make([]string, len(children))
	for i, c := range children {
		ids[i] = c.id
	}
	return ids
}
