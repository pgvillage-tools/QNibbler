package main

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/params"
	"QNibbler/internal/querylib"
)

// Add queries… in the Report builder shows the libraries as a tree, as the
// main window does: the built-in queries, then yours, folders closed. Clicking
// a name opens or closes a folder; only the box ticks. Ticking a folder ticks
// every query in it and its subfolders, except the greyed ones (they ask for
// {name} values); a partly ticked folder says "(3 of 5)". The search shows the
// queries with every word in their path or description and opens their
// folders; ticks stay when the search changes. The chosen queries are added
// in the order of the tree.

const (
	pickBuiltinRoot = "b" // the tree ids of the built-in library start with "b:"
	pickOwnRoot     = "o" // and those of yours with "o:"
)

// pickNode is a folder or a query in the Add queries tree.
type pickNode struct {
	id       string
	name     string
	path     string         // e.g. Built-in / Activity / Blocked sessions
	node     *querylib.Node // nil for a folder
	children []string
	param    bool // asks for {name} values: cannot run in a report (greyed)
	inUse    bool // already in this report
}

func (p *pickNode) folder() bool { return p.node == nil }

// pickTree is the model of the Add queries tree.
type pickTree struct {
	nodes   map[string]*pickNode
	roots   []string
	ticked  map[string]bool // query ids
	visible map[string]bool // nil: everything (no search)
}

// newPickTree makes the tree of the built-in library (nil: not shown) and
// yours; inUse says whether a query is already in the report.
func newPickTree(builtin, own *querylib.Library, inUse func(queryID int) bool) *pickTree {
	t := &pickTree{nodes: map[string]*pickNode{}, ticked: map[string]bool{}}
	var add func(l *querylib.Library, prefix, path string, ids []string) []string
	add = func(l *querylib.Library, prefix, path string, ids []string) []string {
		var out []string
		for _, id := range ids {
			n := l.Get(id)
			if n == nil {
				continue
			}
			p := &pickNode{id: prefix + ":" + id, name: n.Name, path: path + n.Name}
			if n.IsFolder() {
				p.children = add(l, prefix, p.path+" / ", l.ChildIDs(id))
			} else {
				if n.QueryID == 0 {
					continue
				}
				p.node = n
				p.param = len(params.Names(n.SQL)) > 0
				p.inUse = inUse != nil && inUse(n.QueryID)
			}
			t.nodes[p.id] = p
			out = append(out, p.id)
		}
		return out
	}
	if builtin != nil {
		root := &pickNode{id: pickBuiltinRoot, name: "Built-in", path: "Built-in"}
		root.children = add(builtin, pickBuiltinRoot, "Built-in / ", builtin.ChildIDs(""))
		t.nodes[root.id] = root
		t.roots = append(t.roots, root.id)
	}
	if own != nil {
		t.roots = append(t.roots, add(own, pickOwnRoot, "", own.ChildIDs(""))...)
	}
	return t
}

// children are the ids under id ("" for the top) that the search shows.
func (t *pickTree) children(id string) []string {
	ids := t.roots
	if id != "" {
		ids = t.nodes[id].children
	}
	if t.visible == nil {
		return ids
	}
	var out []string
	for _, c := range ids {
		if t.visible[c] {
			out = append(out, c)
		}
	}
	return out
}

// queries are the queries under id (id itself for a query), in tree order.
func (t *pickTree) queries(id string) []*pickNode {
	p := t.nodes[id]
	if p == nil {
		return nil
	}
	if !p.folder() {
		return []*pickNode{p}
	}
	var out []*pickNode
	for _, c := range p.children {
		out = append(out, t.queries(c)...)
	}
	return out
}

// state is how many queries under id are ticked, of those that can be.
func (t *pickTree) state(id string) (ticked, total int) {
	for _, q := range t.queries(id) {
		if q.param {
			continue
		}
		total++
		if t.ticked[q.id] {
			ticked++
		}
	}
	return ticked, total
}

// tick ticks or unticks a query, or every query under a folder; greyed
// queries are skipped.
func (t *pickTree) tick(id string, on bool) {
	for _, q := range t.queries(id) {
		if !q.param {
			t.ticked[q.id] = on
		}
	}
}

// none unticks everything.
func (t *pickTree) none() { t.ticked = map[string]bool{} }

// chosen are the ticked queries in tree order.
func (t *pickTree) chosen() []*querylib.Node {
	var out []*querylib.Node
	for _, r := range t.roots {
		for _, q := range t.queries(r) {
			if t.ticked[q.id] {
				out = append(out, q.node)
			}
		}
	}
	return out
}

// skipped counts the greyed queries in folders of which every other query is
// ticked: those that ticking the folder left out.
func (t *pickTree) skipped() int {
	n := 0
	var walk func(id string) bool // reports whether the folder is wholly ticked
	seen := map[string]bool{}
	walk = func(id string) bool {
		p := t.nodes[id]
		if !p.folder() {
			return p.param || t.ticked[p.id]
		}
		all := true
		for _, c := range p.children {
			if !walk(c) {
				all = false
			}
		}
		if ticked, _ := t.state(id); all && ticked > 0 {
			for _, q := range t.queries(id) {
				if q.param && !seen[q.id] {
					seen[q.id] = true
					n++
				}
			}
		}
		return all
	}
	for _, r := range t.roots {
		walk(r)
	}
	return n
}

// search shows the queries with every word of s in their path or
// description, and the folders above them; it returns those folders, to
// open. An empty search shows everything and opens nothing.
func (t *pickTree) search(s string) []string {
	words := strings.Fields(strings.ToLower(s))
	if len(words) == 0 {
		t.visible = nil
		return nil
	}
	t.visible = map[string]bool{}
	var open []string
	var walk func(id string) bool
	walk = func(id string) bool {
		p := t.nodes[id]
		if !p.folder() {
			text := strings.ToLower(p.path + " " + p.node.Description)
			for _, w := range words {
				if !strings.Contains(text, w) {
					return false
				}
			}
			t.visible[id] = true
			return true
		}
		found := false
		for _, c := range p.children {
			if walk(c) {
				found = true
			}
		}
		if found {
			t.visible[id] = true
			open = append(open, id)
		}
		return found
	}
	for _, r := range t.roots {
		walk(r)
	}
	return open
}

// label is the text next to the box.
func (t *pickTree) label(id string) string {
	p := t.nodes[id]
	if p.folder() {
		if ticked, total := t.state(id); ticked > 0 && ticked < total {
			return fmt.Sprintf("%s  (%d of %d)", p.name, ticked, total)
		}
		return p.name
	}
	switch {
	case p.param:
		return p.name + "  (asks for values: cannot run in a report)"
	case p.inUse:
		return p.name + "  (already in this report)"
	}
	return p.name
}

// count is the line under the tree.
func (t *pickTree) count() string {
	n := len(t.chosen())
	if n == 0 {
		return "Tick queries, or a folder for all its queries. Click a folder's name to open it."
	}
	return countWord(n, "query", "queries") + " chosen"
}

// pickerWidget is the tree of the Add queries dialog, with its search, the
// count and Select none.
func pickerWidget(t *pickTree) (content fyne.CanvasObject, search *widget.Entry) {
	count := widget.NewLabel(t.count())
	var tree *widget.Tree
	tree = widget.NewTree(
		func(id widget.TreeNodeID) []widget.TreeNodeID { return t.children(id) },
		func(id widget.TreeNodeID) bool { return id == "" || t.nodes[id] != nil && t.nodes[id].folder() },
		func(bool) fyne.CanvasObject {
			return container.NewHBox(widget.NewCheck("", nil), widget.NewLabel("query"))
		},
		func(id widget.TreeNodeID, _ bool, o fyne.CanvasObject) {
			row := o.(*fyne.Container)
			box, text := row.Objects[0].(*widget.Check), row.Objects[1].(*widget.Label)
			p := t.nodes[id]
			text.SetText(t.label(id))
			box.OnChanged = nil
			ticked, total := t.state(id)
			box.SetChecked(total > 0 && ticked == total)
			if total == 0 {
				box.Disable()
			} else {
				box.Enable()
			}
			if p.folder() {
				text.TextStyle = fyne.TextStyle{Bold: true}
			} else {
				text.TextStyle = fyne.TextStyle{}
			}
			box.OnChanged = func(on bool) {
				t.tick(id, on)
				count.SetText(t.count())
				tree.Refresh() // the folders above count again
			}
		})
	tree.OnSelected = func(id widget.TreeNodeID) {
		tree.Unselect(id) // a click on a name opens or closes a folder; it ticks nothing
		if p := t.nodes[id]; p != nil && p.folder() {
			tree.ToggleBranch(id)
		}
	}
	search = widget.NewEntry()
	search.SetPlaceHolder("Search: words of the name, folder or description")
	search.OnChanged = func(s string) {
		open := t.search(s)
		if s == "" {
			tree.CloseAllBranches()
		}
		for _, id := range open {
			tree.OpenBranch(id)
		}
		tree.Refresh()
	}
	none := widget.NewButton("Select none", func() {
		t.none()
		count.SetText(t.count())
		tree.Refresh()
	})
	return container.NewBorder(search, container.NewBorder(nil, nil, nil, none, count), nil, nil, tree), search
}
