package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
	"QNibbler/internal/resultset"
)

// Editing the query tree: the buttons under the tree, the edit dialog, and
// "Save to library…" in the SQL tab. Every change is written to the query
// file at once (the first change of a session copies it to .bak first).

func (u *appUI) newTreeButtons() fyne.CanvasObject {
	u.addQueryBtn = widget.NewButtonWithIcon("Query", theme.ContentAddIcon(), func() { u.ensureEditable(u.addQuery) })
	u.addFolderBtn = widget.NewButtonWithIcon("Folder", theme.FolderNewIcon(), func() { u.ensureEditable(u.addFolder) })
	u.editNodeBtn = widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), func() { u.ensureEditable(u.editSelected) })
	u.deleteNodeBtn = widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { u.ensureEditable(u.deleteSelected) })
	u.upBtn = widget.NewButtonWithIcon("", theme.MoveUpIcon(), func() { u.ensureEditable(func() { u.moveSelected(-1) }) })
	u.downBtn = widget.NewButtonWithIcon("", theme.MoveDownIcon(), func() { u.ensureEditable(func() { u.moveSelected(1) }) })
	u.refreshTreeButtons()
	return container.NewHBox(u.addQueryBtn, u.addFolderBtn, u.editNodeBtn, u.deleteNodeBtn, u.upBtn, u.downBtn)
}

func (u *appUI) refreshTreeButtons() {
	if u.editNodeBtn == nil {
		return
	}
	has := u.selected != nil && u.lib.Get(u.selected.ID()) == u.selected
	for _, b := range []*widget.Button{u.editNodeBtn, u.deleteNodeBtn, u.upBtn, u.downBtn} {
		if has {
			b.Enable()
		} else {
			b.Disable()
		}
	}

}

// insertPoint: a selected folder takes new items inside; a selected query
// gets them right after it, in the same folder.
func (u *appUI) insertPoint() (parent, after *querylib.Node) {
	sel := u.selected
	if sel == nil || u.lib.Get(sel.ID()) != sel {
		return nil, nil
	}
	if sel.IsFolder() {
		return sel, nil
	}
	return u.lib.Parent(sel), sel
}

func (u *appUI) addQuery() {
	parent, after := u.insertPoint()
	init := querylib.Node{SQL: u.editor.Text}
	if u.current != nil && strings.TrimSpace(u.editor.Text) == strings.TrimSpace(u.current.SQL) {
		init.SQL = "" // the editor shows another query: start empty
	}
	u.showNodeDialog(nil, false, parent, after, init)
}

func (u *appUI) addFolder() {
	parent, after := u.insertPoint()
	u.showNodeDialog(nil, true, parent, after, querylib.Node{})
}

func (u *appUI) editSelected() {
	n := u.selected
	if n == nil {
		return
	}
	u.showNodeDialog(n, n.IsFolder(), u.lib.Parent(n), nil, *n)
}

func (u *appUI) deleteSelected() {
	n := u.selected
	if n == nil {
		return
	}
	msg := fmt.Sprintf("Delete query %q?", n.Name)
	if n.IsFolder() {
		c := querylib.CountQueries(n)
		msg = fmt.Sprintf("Delete folder %q", n.Name)
		switch c {
		case 0:
			msg += "?"
		case 1:
			msg += " and the query in it?"
		default:
			msg += fmt.Sprintf(" and the %d queries in it?", c)
		}
	}
	msg += u.reportUseNote(n)
	msg += "\n\nThe query file is saved at once. The file as it was before your first\nchange in this session is kept as " + shortPath(u.lib.FilePath()) + ".bak."
	dialog.ShowConfirm("Delete", msg, func(ok bool) {
		if !ok {
			return
		}
		if u.current != nil && querylib.Contains(n, u.current) {
			u.current = nil
			u.queryTitle.SetText("Ad-hoc SQL (deleted from the library)")
		}
		parent := u.lib.Parent(n)
		u.lib.Delete(n)
		u.selected = nil
		u.libraryChanged(parent)
	}, u.w)
}

func (u *appUI) moveSelected(delta int) {
	n := u.selected
	if n == nil {
		return
	}
	if !u.lib.Move(n, delta) {
		u.setStatus("Already at the edge of its folder (use Edit to move it to another folder)")
		return
	}
	u.libraryChanged(n)
}

// saveEditorToLibrary stores the SQL of the editor (and the chart chosen in
// the Chart tab) as a new query or into the query it came from.
func (u *appUI) saveEditorToLibrary() {
	if strings.TrimSpace(u.editor.Text) == "" {
		u.setStatus("The editor is empty: nothing to save")
		return
	}
	u.ensureEditable(func() {
		withChart := func(n querylib.Node) querylib.Node {
			kind := strings.ToLower(u.chartType.Selected)
			li, vi := u.chartLabel.SelectedIndex(), u.chartValue.SelectedIndex()
			wide := kind == "heatmap" && u.wideHeat()
			if wide {
				vi = max(vi, 0) // the wide form needs only the rows column
			}
			if kind != "" && kind != "none" && li >= 0 && vi >= 0 && u.master.res.HasColumns() {
				n.GraphType, n.LabCol, n.ValCol, n.ColCol, n.Color = kind, li, vi, 0, ""
				n.HeatLayout = heatLayoutToStore(kind, u.chartLayout.Selected)
				if kind == "heatmap" && !wide {
					n.ColCol = max(u.chartCol.SelectedIndex(), 0)
				}
				if wide {
					n.ValCol = 0
				}
				if kind != "pie" {
					n.Color = colorToStore(u.chartColor.Selected)
				}
			}
			return n
		}
		cur := u.current
		if cur == nil || u.lib.Get(cur.ID()) != cur {
			parent, after := u.insertPoint()
			u.showNodeDialog(nil, false, parent, after, withChart(querylib.Node{SQL: u.editor.Text}))
			return
		}
		d := dialog.NewConfirm("Save to library",
			fmt.Sprintf("Update query %q with the SQL in the editor,\nor save it as a new query next to it?", cur.Name),
			func(update bool) {
				if update {
					upd := withChart(*cur)
					upd.SQL = u.editor.Text
					u.showNodeDialog(cur, false, u.lib.Parent(cur), nil, upd)
				} else {
					fresh := withChart(querylib.Node{SQL: u.editor.Text, Description: cur.Description})
					u.showNodeDialog(nil, false, u.lib.Parent(cur), cur, fresh)
				}
			}, u.w)
		d.SetConfirmText("Update " + cur.Name)
		d.SetDismissText("Save as new")
		d.Show()
	})
}

// showNodeDialog edits an existing node, or (existing == nil) makes a new
// folder or query in parent, after `after`. init holds the values to show.
func (u *appUI) showNodeDialog(existing *querylib.Node, folder bool, parent, after *querylib.Node, init querylib.Node) {
	name := widget.NewEntry()
	name.SetText(init.Name)
	name.SetPlaceHolder("Name in the tree")

	// folder choices; a folder cannot go into itself
	choices := []*querylib.Node{nil}
	labels := []string{"(top level)"}
	for _, f := range u.lib.Folders() {
		if existing != nil && existing.IsFolder() && querylib.Contains(existing, f) {
			continue
		}
		choices = append(choices, f)
		labels = append(labels, u.lib.Path(f))
	}
	folderSel := widget.NewSelect(labels, nil)
	folderSel.SetSelectedIndex(0)
	for i, c := range choices {
		if c == parent {
			folderSel.SetSelectedIndex(i)
		}
	}

	desc := newTextBox() // Tab moves on to the next field
	desc.SetMinRowsVisible(2)
	desc.SetText(init.Description)
	desc.SetPlaceHolder("Shown above the SQL")

	items := []*widget.FormItem{
		widget.NewFormItem("Name", name),
		widget.NewFormItem("Folder", folderSel),
	}
	var typ *widget.Entry
	var cc *chartCols
	var sf *statusFields
	var sql, detailName, detailSQL *widget.Entry
	if !folder {
		typ = widget.NewEntry()
		typ.SetText(init.Type)
		typ.SetPlaceHolder("optional, free text")
		names, kinds := u.resultColumnsFor(init.SQL)
		cc = newChartCols(names, kinds, init.Graph(), init.LabCol, init.ColCol, init.ValCol, init.Color, layoutOf(&init))
		sf = u.newStatusFields(init, names, existing)
		sql = widget.NewMultiLineEntry()
		sql.TextStyle = fyne.TextStyle{Monospace: true}
		sql.Wrapping = fyne.TextWrapOff
		sql.SetMinRowsVisible(6)
		detailName = widget.NewEntry()
		detailName.SetPlaceHolder("e.g. Tables of {usename}")
		detailSQL = widget.NewMultiLineEntry()
		detailSQL.TextStyle = fyne.TextStyle{Monospace: true}
		detailSQL.Wrapping = fyne.TextWrapOff
		detailSQL.SetMinRowsVisible(4)
		detailSQL.SetPlaceHolder("optional: runs when a row is clicked, e.g.\nselect tablename from pg_tables where tableowner = {usename}")
		if init.Detail != nil {
			detailName.SetText(init.Detail.Name)
			detailSQL.SetText(init.Detail.SQL)
		}
		sql.SetText(init.SQL)
		// the column dropdowns follow the SQL while it is typed
		var timer *time.Timer
		sql.OnChanged = func(text string) {
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(600*time.Millisecond, func() {
				fyne.Do(func() {
					if sql.Text != text {
						return // typed on: a newer timer follows
					}
					u.describeColumns(text, func(n []string, k []resultset.Kind) {
						if sql.Text == text {
							cc.setColumns(n, k)
							sf.setColumns(n)
						}
					})
				})
			})
		}
		if names == nil && strings.TrimSpace(init.SQL) != "" {
			u.describeColumns(init.SQL, func(n []string, k []resultset.Kind) {
				if sql.Text == init.SQL {
					cc.setColumns(n, k)
					sf.setColumns(n)
				}
			})
		}
		chartItem := widget.NewFormItem("Chart", cc.row())
		chartItem.HintText = "The column names follow the SQL (numbers count from 0)"
		items = append(items,
			widget.NewFormItem("Type", typ),
			widget.NewFormItem("Description", desc),
			chartItem,
			widget.NewFormItem("SQL", u.withFormat(sql)),
			widget.NewFormItem("Detail name", detailName),
			detailItem(u.withFormat(detailSQL)),
		)
		rep := widget.NewFormItem("Report", sf.button(func() string {
			if n := strings.TrimSpace(name.Text); n != "" {
				return n
			}
			return "new query"
		}, u.w))
		items = append(items, rep)
	} else {
		items = append(items, widget.NewFormItem("Description", desc))
	}

	what := "query"
	if folder {
		what = "folder"
	}
	title := "New " + what
	if existing != nil {
		title = "Edit " + what
	}

	var d *dialog.FormDialog
	d = dialog.NewForm(title, "Save", "Cancel", items, func(ok bool) {
		if !ok {
			return
		}
		with := querylib.Node{Name: strings.TrimSpace(name.Text), Description: strings.TrimSpace(desc.Text)}
		if !folder {
			with.Type, with.SQL = typ.Text, sql.Text
			if strings.TrimSpace(detailSQL.Text) != "" {
				with.Detail = &querylib.Node{Name: strings.TrimSpace(detailName.Text), SQL: detailSQL.Text}
			}
			if err := sf.apply(&with); err != nil {
				with.Status, with.MinVersion, with.See = init.Status, init.MinVersion, init.See
				u.retryNode(err, existing, folder, parent, after, with)
				return
			}
			with.GraphType, with.LabCol, with.ColCol, with.ValCol, with.Color, with.HeatLayout = "", 0, 0, 0, "", ""
			if g := cc.graph.Selected; g != "none" && g != "" {
				with.GraphType = g
				with.LabCol, with.ColCol, with.ValCol = cc.chosen()
				with.Color = cc.chosenColor()
				with.HeatLayout = heatLayoutToStore(g, cc.layout.Selected)
				if n := len(cc.names); cc.names != nil && (with.LabCol >= n || with.ColCol >= n || with.ValCol >= n) {
					u.retryNode(fmt.Errorf("the chart uses a column the query does not have (it has %d: %s)",
						n, strings.Join(cc.names, ", ")), existing, folder, parent, after, with)
					return
				}
			}
		}
		newParent := choices[max(folderSel.SelectedIndex(), 0)]
		oldSQL := ""
		if existing != nil {
			oldSQL = existing.SQL
		}
		var target *querylib.Node
		var err error
		if existing != nil {
			target = existing
			err = u.lib.Update(existing, newParent, with)
		} else {
			target = &with
			if folder {
				target.Children = []*querylib.Node{}
			}
			if newParent != parent {
				after = nil
			}
			err = u.lib.Add(newParent, target, after)
		}
		if err != nil {
			u.retryNode(err, existing, folder, newParent, after, with)
			return
		}
		if target == u.current {
			u.showQueryHeader(target)
			u.followSQL(target, oldSQL)
		}
		u.libraryChanged(target)
	}, u.w)
	name.OnSubmitted = func(string) { d.Submit() }
	if folder {
		d.Resize(fyne.NewSize(520, 300))
	} else {
		d.Resize(fyne.NewSize(900, 680))
	}
	d.Show()
	u.w.Canvas().Focus(name)
}

// retryNode shows a problem and reopens the dialog with what was typed.
func (u *appUI) retryNode(err error, existing *querylib.Node, folder bool, parent, after *querylib.Node, with querylib.Node) {
	e := dialog.NewError(err, u.w)
	e.SetOnClosed(func() { u.showNodeDialog(existing, folder, parent, after, with) })
	e.Show()
}

// ensureEditable runs next when the library is a file. Without a query file
// yet, the first change starts one: queries.json in the data folder, holding
// only what the user adds (the built-in queries stay in the Built-in branch).
func (u *appUI) ensureEditable(next func()) { u.ensureEditableIn(u.w, next) }

// ensureEditableIn is ensureEditable with its questions in window win (the
// Report builder asks in its own window).
func (u *appUI) ensureEditableIn(win fyne.Window, next func()) {
	if u.lib.Editable() {
		next()
		return
	}
	path := u.data.QueryFile()
	if u.cfg.QueryFile != "" || fileExists(path) {
		// a query file is set but could not be loaded: never overwrite it
		f := u.cfg.QueryFile
		if f == "" {
			f = path
		}
		dialog.ShowError(fmt.Errorf("the query file %s could not be loaded, so the starter library is shown.\n"+
			"Fix or remove that file first (File > Reload query file shows the problem)", f), win)
		return
	}
	dialog.ShowConfirm("Start your own query library",
		"Your own queries and folders are saved in\n"+path+".\n\n"+
			"The built-in queries stay in the Built-in branch, read-only, and come new\n"+
			"with every version of QNibbler; they are not copied into your file.\n\n"+u.dataFolderNote(),
		func(ok bool) {
			if !ok {
				return
			}
			lib := u.lib
			if lib.Source == querylib.BuiltinSource {
				lib = querylib.Empty() // never turn the built-in library into your own
			}
			if err := lib.SaveAs(path); err != nil {
				dialog.ShowError(fmt.Errorf("saving %s: %v", path, err), win)
				return
			}
			if lib != u.lib {
				u.setLibrary(lib)
			}
			u.updateTreeInfo()
			u.setStatus("The query library is now " + path)
			next()
		}, win)
}

// libraryChanged saves the library, refreshes the tree and shows focus.
func (u *appUI) libraryChanged(focus *querylib.Node) {
	err := u.lib.Save(false)
	switch {
	case errors.Is(err, querylib.ErrChangedOnDisk):
		dialog.ShowConfirm("Query file changed outside QNibbler",
			shortPath(u.lib.FilePath())+" was changed by another program since QNibbler loaded it.\n\n"+
				"Overwrite it with the tree as shown here?\n"+
				"No keeps the file as it is; your change then only exists in this window\n"+
				"(File > Reload query file shows the file's version).",
			func(ok bool) {
				if ok {
					if err := u.lib.Save(true); err != nil {
						dialog.ShowError(err, u.w)
						return
					}
					u.setStatus("Saved to " + u.lib.FilePath())
				}
			}, u.w)
	case err != nil:
		dialog.ShowError(fmt.Errorf("saving the query file: %v", err), u.w)
	default:
		u.setStatus("Saved to " + u.lib.FilePath())
	}
	u.tree.Refresh()
	u.updateTreeInfo()
	u.reveal(focus)
}

// reveal opens the folders above n and selects it (without running it);
// n may be a query of our library or of the Built-in branch.
func (u *appUI) reveal(n *querylib.Node) {
	u.selected = nil
	if u.isBuiltin(n) {
		u.tree.OpenBranch(builtinRoot)
		for p := u.builtin.Parent(n); p != nil; p = u.builtin.Parent(p) {
			u.tree.OpenBranch(builtinTreeID(p.ID()))
		}
		id := builtinTreeID(n.ID())
		u.suppressTree = true
		u.tree.Select(id)
		u.suppressTree = false
		u.tree.ScrollTo(id)
		u.selected = n
	} else if n != nil && u.lib.Get(n.ID()) == n {
		for p := u.lib.Parent(n); p != nil; p = u.lib.Parent(p) {
			u.tree.OpenBranch(p.ID())
		}
		u.suppressTree = true
		u.tree.Select(n.ID())
		u.suppressTree = false
		u.tree.ScrollTo(n.ID())
		u.selected = n
	} else {
		u.tree.UnselectAll()
	}
	u.refreshTreeButtons()
}

// detailItem is the form row for the detail SQL, with a short explanation.
func detailItem(e fyne.CanvasObject) *widget.FormItem {
	it := widget.NewFormItem("Detail SQL", e)
	it.HintText = "{column} = that column of the clicked row, as a quoted value; {column:ident} = as a name"
	return it
}

// reportUseNote: a line for the delete question when reports use the query
// (or a query in the folder): those reports will show it as removed.
func (u *appUI) reportUseNote(n *querylib.Node) string {
	var ids []int
	var walk func(n *querylib.Node)
	walk = func(n *querylib.Node) {
		if n.IsFolder() {
			for _, c := range n.Children {
				walk(c)
			}
		} else if n.QueryID > 0 {
			ids = append(ids, n.QueryID)
		}
	}
	walk(n)
	specs, err := report.LoadSpecs(u.reportsFile())
	if err != nil || len(ids) == 0 {
		return ""
	}
	return reportUseText(specs.UsesOf(ids...))
}

// reportUseText: "\n\nUsed in the report Weekly (chapter Vacuum)." for up to 3 reports.
func reportUseText(uses []report.Use) string {
	if len(uses) == 0 {
		return ""
	}
	var names []string
	for i, x := range uses {
		if i == 3 {
			names = append(names, fmt.Sprintf("and %d more", len(uses)-3))
			break
		}
		names = append(names, fmt.Sprintf("%s (chapter %s)", x.Report, x.Chapter))
	}
	word := "the report"
	if len(uses) > 1 {
		word = "the reports"
	}
	return "\n\nUsed in " + word + " " + strings.Join(names, ", ") + ".\nThere it will show as a query that is no longer in the library."
}
