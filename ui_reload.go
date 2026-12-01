package main

import (
	"time"

	"fyne.io/fyne/v2"

	"QNibbler/internal/querylib"
	"QNibbler/internal/sqlfmt"
)

// The query file can be edited outside QNibbler (a text editor, git, another
// user). QNibbler looks at it every two seconds and reloads it when it has
// changed: the tree, the open query and its SQL follow the file.

func (u *appUI) watchQueryFile() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for range t.C {
		fyne.Do(u.checkQueryFile)
	}
}

// checkQueryFile reloads the query file when it changed on disk.
func (u *appUI) checkQueryFile() {
	if u.lib == nil || !u.lib.ChangedOnDisk() {
		return
	}
	disk := u.lib.DiskModTime()
	if !u.badReload.IsZero() && disk.Equal(u.badReload) {
		return // this version of the file was already found broken
	}
	path := u.lib.FilePath()
	lib, err := querylib.Load(path)
	if err != nil {
		// often a half-saved file: try again when it changes once more
		u.badReload = disk
		u.setStatus("The query file changed but cannot be read yet: " + err.Error())
		return
	}
	u.badReload = time.Time{}
	u.applyReloaded(lib)
}

// applyReloaded puts a reloaded library in place, keeping the selection and
// the open query where they still exist.
func (u *appUI) applyReloaded(lib *querylib.Library) {
	// only nodes of our library follow the file; a built-in query stays as it is
	var selectedID, currentID, oldSQL string
	if u.selected != nil && u.lib.Get(u.selected.ID()) == u.selected {
		selectedID = u.selected.ID()
	}
	if u.current != nil && u.lib.Get(u.current.ID()) == u.current {
		currentID, oldSQL = u.current.ID(), u.current.SQL
	}
	keepSelected := u.isBuiltin(u.selected)
	u.lib = lib
	u.tree.Refresh()
	u.updateTreeInfo()

	if !keepSelected {
		u.selected = lib.Get(selectedID)
	}
	u.refreshTreeButtons()

	msg := "The query file was changed outside QNibbler: reloaded " + shortPath(lib.FilePath())
	if currentID != "" {
		if cur := lib.Get(currentID); cur != nil && !cur.IsFolder() {
			u.current = cur
			u.showQueryHeader(cur)
			if note := u.followSQL(cur, oldSQL); note != "" {
				msg += " · " + note
			}
		} else {
			u.current = nil
			u.queryTitle.SetText("Ad-hoc SQL (the query is no longer in the query file)")
		}
	}
	u.setStatus(msg)
}

// followSQL shows the query's new SQL in the editor, unless the editor holds
// changes of the user (text other than the old SQL). It returns a note for
// the status bar ("" when nothing needs saying).
func (u *appUI) followSQL(n *querylib.Node, oldSQL string) string {
	if n.SQL == oldSQL {
		return ""
	}
	if sqlfmt.Same(u.editor.Text, oldSQL) {
		u.editor.SetText(n.SQL)
		return "the SQL of " + n.Name + " was updated"
	}
	return "the SQL of " + n.Name + " changed, but the editor has your own changes: they were kept (Save to library… or click the query again)"
}
