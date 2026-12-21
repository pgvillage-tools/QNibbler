package main

import (
	"fmt"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/querylib"
	"QNibbler/internal/sqlguard"
)

// loadLibrary reads the query file. On an error it explains and falls back to
// the starter library, so the window always has a tree. With verbose, the
// warnings of a successful load are shown in a dialog too.
func (u *appUI) loadLibrary(path string, verbose bool) *querylib.Library {
	if strings.TrimSpace(path) == "" {
		// no query file yet: an empty library of your own, the built-in queries
		// beside it in the Built-in branch (never copied into your file)
		return querylib.Empty()
	}
	lib, err := querylib.Load(path)
	if err != nil {
		msg := fmt.Errorf("%v\n\nThe built-in starter library is shown instead.\nChoose another file with File > Open query file…", err)
		fyne.Do(func() { dialog.ShowError(msg, u.w) })
		return querylib.Starter()
	}
	if len(lib.Warnings) > 0 && verbose {
		w := lib.Warnings
		if len(w) > 15 {
			w = append(w[:15:15], fmt.Sprintf("… and %d more", len(lib.Warnings)-15))
		}
		dialog.ShowInformation("Query file loaded with warnings", strings.Join(w, "\n"), u.w)
	}
	return lib
}

func (u *appUI) setLibrary(lib *querylib.Library) {
	u.lib = lib
	u.selected = nil
	u.refreshTreeButtons()
	u.tree.UnselectAll()
	u.tree.Refresh()
	u.updateTreeInfo()
	msg := fmt.Sprintf("Loaded %s from %s", countWord(lib.Count(), "query", "queries"), lib.Source)
	if lib.Source == querylib.NoFileSource {
		msg = "No query file of your own yet: the built-in queries are in the Built-in branch; + Query or + Folder starts your own"
	}
	if n := len(lib.Warnings); n > 0 {
		msg += fmt.Sprintf(" (%s: File > Reload query file shows them)", countWord(n, "warning", "warnings"))
	}
	u.setStatus(msg)
}

func (u *appUI) updateTreeInfo() {
	src := u.lib.Source
	if src != querylib.BuiltinSource && src != querylib.NoFileSource {
		src = shortPath(src)
	}
	u.treeInfo.SetText(fmt.Sprintf("%s · %s", countWord(u.lib.Count(), "query", "queries"), src))
}

// onTreeSelected: a folder opens or closes; a query is loaded (and run).
func (u *appUI) onTreeSelected(id widget.TreeNodeID) {
	if u.suppressTree {
		return
	}
	if id == builtinRoot {
		u.tree.ToggleBranch(id)
		u.tree.Unselect(id)
		return
	}
	n := u.treeNode(id)
	if n == nil {
		return
	}
	u.selected = n
	u.refreshTreeButtons()
	if n.IsFolder() {
		u.tree.ToggleBranch(id)
		u.tree.Unselect(id)
		return
	}
	u.openQuery(n)
}

// showQueryHeader shows the path, ID and description of a query above the editor.
func (u *appUI) showQueryHeader(n *querylib.Node) {
	u.queryTitle.SetText(u.pathOf(n))
	desc := n.Description
	if n.Type != "" {
		desc = strings.TrimSpace(desc + "  (type: " + n.Type + ")")
	}
	if desc == "" {
		desc = "Press Run to execute."
	}
	u.queryDesc.SetText(desc)
}

func (u *appUI) openQuery(n *querylib.Node) {
	u.current = n
	u.editor.SetText(n.SQL)
	u.showQueryHeader(n)

	kind := sqlguard.Classify(n.SQL)
	switch {
	case kind == sqlguard.Empty:
		u.setStatus("This query has no SQL")
		u.tabs.Select(u.tabSQL)
	case !u.connected():
		u.setStatus("Not connected: connect first (Connect… at the top left)")
		u.tabs.Select(u.tabSQL)
	case kind == sqlguard.Write:
		u.setStatus("This query can change data: check it and press Run")
		u.tabs.Select(u.tabSQL)
	case !u.autoRun.Checked:
		u.setStatus("Press Run (or " + shortcutHint() + ")")
		u.tabs.Select(u.tabSQL)
	case u.busy:
		u.setStatus("Busy: press Run when the current statement is done")
	default:
		u.runSQL(n.SQL, n, false)
	}
}

// --- query file menu actions

// setQueryFile switches the query library ("" = the shared one in the data folder).
func (u *appUI) setQueryFile(path string) {
	u.cfg.QueryFile = path
	u.saveSettings()
	u.setLibrary(u.loadLibrary(u.queryFile(), true))
}

func (u *appUI) openQueryFile() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, u.w)
			return
		}
		if r == nil {
			return
		}
		path := r.URI().Path()
		r.Close()
		u.setQueryFile(path)
	}, u.w)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
	d.Resize(fyne.NewSize(800, 560))
	d.Show()
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// shortPath shows a path with ~ for the home folder.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
