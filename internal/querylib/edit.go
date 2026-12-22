package querylib

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Editing the library. Every change rebuilds the IDs (they are paths of
// names), so callers look nodes up again by pointer, not by an old ID.

// FileMode is the rights the query file and its .bak are written with
// (QNibbler sets 0664 in a shared data folder).
var FileMode os.FileMode = 0o644

// ErrBuiltin: the built-in starter library cannot be changed; save it as a file first.
var ErrBuiltin = errors.New("the built-in starter library cannot be changed: save it as your own query file first")

// ErrChangedOnDisk: the file was changed by something else since it was loaded.
var ErrChangedOnDisk = errors.New("the query file was changed outside QNibbler since it was loaded")

// ChangedOnDisk reports whether the file was changed by something else since
// it was loaded or last saved (false for the built-in library or a missing file).
func (l *Library) ChangedOnDisk() bool {
	if !l.Editable() || l.modTime.IsZero() {
		return false
	}
	fi, err := os.Stat(l.path)
	return err == nil && !fi.ModTime().Equal(l.modTime)
}

// DiskModTime is the modification time of the file now (zero if unknown).
func (l *Library) DiskModTime() time.Time {
	if !l.Editable() {
		return time.Time{}
	}
	if fi, err := os.Stat(l.path); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// Editable reports whether the library comes from a file.
func (l *Library) Editable() bool { return l != nil && l.path != "" }

// FilePath is the file the library is saved to ("" for the built-in library).
func (l *Library) FilePath() string { return l.path }

// Parent gives the folder a node is in (nil = top level).
func (l *Library) Parent(n *Node) *Node {
	if n == nil {
		return nil
	}
	return l.Get(l.parent[n.id])
}

// Folders lists every folder, in tree order, for "move to folder" choices.
func (l *Library) Folders() []*Node {
	var out []*Node
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			if n.IsFolder() {
				out = append(out, n)
				walk(n.Children)
			}
		}
	}
	walk(l.Roots)
	return out
}

// Contains reports whether n is inside folder (at any depth), or is folder itself.
func Contains(folder, n *Node) bool {
	if folder == nil || n == nil {
		return false
	}
	if folder == n {
		return true
	}
	for _, c := range folder.Children {
		if Contains(c, n) {
			return true
		}
	}
	return false
}

// siblings returns a pointer to the list a node lives in (parent nil = roots).
func (l *Library) siblings(parent *Node) *[]*Node {
	if parent == nil {
		return &l.Roots
	}
	return &parent.Children
}

func (l *Library) checkName(name string, parent *Node, self *Node) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("a name is needed")
	}
	for _, s := range *l.siblings(parent) {
		if s != self && s.Name == name {
			where := "at the top level"
			if parent != nil {
				where = "in folder " + parent.Name
			}
			return fmt.Errorf("there is already a %q %s", name, where)
		}
	}
	return nil
}

// NewQuery and NewFolder make nodes to Add.
func NewQuery(name, sql string) *Node { return &Node{Name: strings.TrimSpace(name), SQL: sql} }
func NewFolder(name string) *Node     { return &Node{Name: strings.TrimSpace(name), Children: []*Node{}} }

// Add puts n in parent (nil = top level), after `after` when that is one of
// its children, otherwise at the end.
func (l *Library) Add(parent, n, after *Node) error {
	if parent != nil && !parent.IsFolder() {
		return fmt.Errorf("%q is not a folder", parent.Name)
	}
	n.Name = strings.TrimSpace(n.Name)
	if err := l.checkName(n.Name, parent, nil); err != nil {
		return err
	}
	l.numberNew(n)
	list := l.siblings(parent)
	pos := len(*list)
	for i, s := range *list {
		if s == after {
			pos = i + 1
		}
	}
	*list = append(*list, nil)
	copy((*list)[pos+1:], (*list)[pos:])
	(*list)[pos] = n
	l.reindex()
	return nil
}

// numberNew gives the queries of a node that is being added a number of this
// library: a new query, a copy of one of ours or of a built-in query (a copy
// is a query of your own) gets the next free number.
func (l *Library) numberNew(n *Node) {
	lo, hi := l.idRange()
	used := map[int]bool{}
	for _, q := range l.queries() {
		used[q.QueryID] = true
	}
	l.NextID = max(l.NextID, lo)
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.IsFolder() {
			for _, c := range n.Children {
				walk(c)
			}
			return
		}
		if n.QueryID < lo || n.QueryID > hi || used[n.QueryID] {
			n.QueryID = l.NextID
			l.NextID++
		}
		used[n.QueryID] = true
	}
	walk(n)
}

// Update changes a node's fields (from `with`) and, when newParent differs,
// moves it to the end of that folder. The children of a folder are kept.
func (l *Library) Update(n *Node, newParent *Node, with Node) error {
	if newParent != nil && !newParent.IsFolder() {
		return fmt.Errorf("%q is not a folder", newParent.Name)
	}
	if n.IsFolder() && Contains(n, newParent) {
		return errors.New("a folder cannot be moved into itself")
	}
	if err := l.checkName(with.Name, newParent, n); err != nil {
		return err
	}
	oldParent := l.Parent(n)
	n.Name = strings.TrimSpace(with.Name)
	n.Type = strings.TrimSpace(with.Type)
	n.Description = strings.TrimSpace(with.Description)
	if !n.IsFolder() {
		n.SQL = with.SQL
		n.GraphType = with.GraphType
		n.LabCol, n.ValCol, n.ColCol = with.LabCol, with.ValCol, with.ColCol
		n.HeatLayout = with.HeatLayout
		n.Color = with.Color
		n.Status, n.MinVersion, n.See = with.Status, with.MinVersion, with.See
		n.Detail = with.Detail
		// the internal number stays: reports rely on it
	}
	if newParent != oldParent {
		l.remove(n, oldParent)
		list := l.siblings(newParent)
		*list = append(*list, n)
	}
	l.reindex()
	return nil
}

func (l *Library) remove(n, parent *Node) {
	list := l.siblings(parent)
	for i, s := range *list {
		if s == n {
			*list = append((*list)[:i], (*list)[i+1:]...)
			return
		}
	}
}

// Delete removes a node (a folder with everything in it).
func (l *Library) Delete(n *Node) {
	l.remove(n, l.Parent(n))
	l.reindex()
}

// Move shifts a node up (-1) or down (+1) within its folder; false at the edge.
func (l *Library) Move(n *Node, delta int) bool {
	list := l.siblings(l.Parent(n))
	for i, s := range *list {
		if s != n {
			continue
		}
		j := i + delta
		if j < 0 || j >= len(*list) {
			return false
		}
		(*list)[i], (*list)[j] = (*list)[j], (*list)[i]
		l.reindex()
		return true
	}
	return false
}

// CountQueries counts the queries in a folder (1 for a query).
func CountQueries(n *Node) int {
	if !n.IsFolder() {
		return 1
	}
	c := 0
	for _, ch := range n.Children {
		c += CountQueries(ch)
	}
	return c
}

// JSON gives the library as it is written to a file.
func (l *Library) JSON() ([]byte, error) {
	file := struct {
		NextID  int     `json:"next_id"`
		Queries []*Node `json:"queries"`
	}{l.NextID, l.Roots}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Save writes the library back to its file. The first save of a session
// copies the file to <file>.bak; a file changed by something else is not
// overwritten unless force is set (ErrChangedOnDisk).
func (l *Library) Save(force bool) error {
	if !l.Editable() {
		return ErrBuiltin
	}
	if fi, err := os.Stat(l.path); err == nil && !force && !l.modTime.IsZero() && !fi.ModTime().Equal(l.modTime) {
		return ErrChangedOnDisk
	}
	if !l.backedUp {
		if err := copyFile(l.path, l.path+".bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("making the backup %s.bak: %w", l.path, err)
		}
		l.backedUp = true
	}
	return l.writeTo(l.path)
}

// SaveAs writes the library to a new file and makes it the library's file
// (used to turn the built-in library into your own). The queries of the
// built-in library become queries of your own, with numbers from 1000.
func (l *Library) SaveAs(path string) error {
	if l.builtin {
		for _, n := range l.queries() {
			n.QueryID = 0
		}
		l.builtin, l.NextID = false, 0
		l.number()
	}
	if err := l.writeTo(path); err != nil {
		return err
	}
	l.path, l.Source, l.backedUp = path, path, true
	return nil
}

func (l *Library) writeTo(path string) error {
	data, err := l.JSON()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".qnibbler-queries-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), FileMode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	if fi, err := os.Stat(path); err == nil {
		l.modTime = fi.ModTime()
	} else {
		l.modTime = time.Time{}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, FileMode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
