package main

import (
	"strings"

	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/querylib"
)

// The tree shows two libraries: on top a read-only branch "Built-in" (in
// italics) with the starter library of this QNibbler version, so new and
// improved queries arrive with every update; below it the user's library (the
// shared query file, editable).
//
// Tree IDs of built-in nodes carry a prefix, so they never clash with the IDs
// of the user's library (which may hold the same paths).

const (
	builtinRoot = "\x1ebuilt-in" // the tree ID of the Built-in branch
	builtinSep  = "\x1d"         // between the prefix and the library's own ID
)

func builtinTreeID(inner string) string { return builtinRoot + builtinSep + inner }

// innerID gives the library ID of a built-in tree ID.
func innerID(id string) (string, bool) {
	if !strings.HasPrefix(id, builtinRoot+builtinSep) {
		return "", false
	}
	return strings.TrimPrefix(id, builtinRoot+builtinSep), true
}

// showBuiltin: the Built-in branch is shown unless the tree already is the
// built-in library (no query file).
func (u *appUI) showBuiltin() bool {
	return u.builtin != nil && u.lib != nil && u.lib.Source != querylib.BuiltinSource
}

// isBuiltin reports whether n is a node of the built-in library.
func (u *appUI) isBuiltin(n *querylib.Node) bool {
	return n != nil && u.showBuiltin() && u.builtin.Get(n.ID()) == n
}

func (u *appUI) treeChildIDs(id string) []string {
	switch {
	case id == "":
		ids := u.lib.ChildIDs("")
		if u.showBuiltin() {
			ids = append([]string{builtinRoot}, ids...) // the Built-in branch on top
		}
		return ids
	case id == builtinRoot:
		return prefixIDs(u.builtin.ChildIDs(""))
	}
	if inner, ok := innerID(id); ok {
		return prefixIDs(u.builtin.ChildIDs(inner))
	}
	return u.lib.ChildIDs(id)
}

func prefixIDs(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = builtinTreeID(id)
	}
	return out
}

func (u *appUI) treeIsBranch(id string) bool {
	if id == builtinRoot {
		return true
	}
	if inner, ok := innerID(id); ok {
		return u.builtin.IsBranch(inner)
	}
	return u.lib.IsBranch(id)
}

// treeNode gives the node of a tree ID (nil for the Built-in branch itself).
func (u *appUI) treeNode(id string) *querylib.Node {
	if inner, ok := innerID(id); ok {
		return u.builtin.Get(inner)
	}
	if id == builtinRoot {
		return nil
	}
	return u.lib.Get(id)
}

// treeIDOf gives the tree ID of a node of either library.
func (u *appUI) treeIDOf(n *querylib.Node) string {
	if u.isBuiltin(n) {
		return builtinTreeID(n.ID())
	}
	return n.ID()
}

// updateTreeItem draws one row of the tree; built-in rows are in italics
// (in the normal text colour, so they stay readable, also when selected).
func (u *appUI) updateTreeItem(id string, branch bool, l *widget.Label) {
	l.Importance = widget.MediumImportance
	l.TextStyle.Bold = branch
	l.TextStyle.Italic = strings.HasPrefix(id, builtinRoot)
	if id == builtinRoot {
		l.SetText("Built-in · QNibbler " + shortVersion() + " (read-only)")
		l.Refresh()
		return
	}
	name := id
	if n := u.treeNode(id); n != nil {
		name = n.Name
	}
	l.SetText(name)
	l.Refresh()
}

// pathOf: "Activity / Active queries", or "Built-in / Activity / …".
func (u *appUI) pathOf(n *querylib.Node) string {
	if u.isBuiltin(n) {
		return "Built-in / " + u.builtin.Path(n)
	}
	return u.lib.Path(n)
}
