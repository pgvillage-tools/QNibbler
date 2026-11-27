package main

import (
	"context"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"QNibbler/internal/params"
	"QNibbler/internal/querylib"
	"QNibbler/internal/sqlguard"
)

// Master-detail: a query in the tree can have a detail query. After the
// master ran, clicking a cell of one of its rows runs the detail with that
// row's values ({column} in the detail SQL, see internal/params), and the
// detail result appears in a second grid below the first.

// setupDetail shows or hides the detail grid for a new master result.
func (u *appUI) setupDetail(node *querylib.Node) {
	u.detailKey = ""
	if node.HasDetail() && u.master.res.HasColumns() {
		u.detailFor = node
		u.detail.clear("Click a row above to run the detail query for that row.")
		u.detail.title.SetText(detailName(node))
		split := container.NewVSplit(u.master.box, u.detail.box)
		split.Offset = 0.55
		u.dataBox.Objects = []fyne.CanvasObject{split}
	} else {
		u.detailFor = nil
		u.dataBox.Objects = []fyne.CanvasObject{u.master.box}
	}
	u.dataBox.Refresh()
}

func detailName(node *querylib.Node) string {
	if n := strings.TrimSpace(node.Detail.Name); n != "" {
		return n
	}
	return "Detail of " + node.Name
}

// runDetail runs the detail query for row i of the master.
func (u *appUI) runDetail(i int) {
	node := u.detailFor
	if node == nil || !node.HasDetail() {
		return
	}
	values, nulls, ok := u.master.row(i)
	if !ok {
		return
	}
	row := params.Row{Columns: u.master.res.Columns, Values: values, Nulls: nulls}
	title := params.Text(detailName(node), row)
	sql, err := params.Fill(node.Detail.SQL, row)
	if err != nil {
		u.detail.title.SetText(title)
		u.detail.clear("")
		u.detail.setMessage(err.Error(), true)
		return
	}
	if sql == u.detailKey {
		return // same row (or same values) as the detail shown
	}
	switch {
	case !u.connected():
		u.detail.setMessage("Not connected: connect first to run the detail query.", true)
		return
	case u.busy:
		u.setStatus("Busy: click the row again when the current statement is done")
		return
	case sqlguard.Classify(sql) == sqlguard.Write:
		u.detail.setMessage("The detail query can change data or settings, so it is not run on a click. Open it in the editor to run it yourself.", true)
		return
	}

	u.detail.title.SetText(title)
	u.detail.setMessage("Running…", false)
	sess, maxRows := u.sess, u.cfg.MaxRows
	u.setBusy(true, "Running the detail query… (Stop cancels it on the server)")
	go func() {
		res, err := sess.Run(context.Background(), sql, maxRows)
		fyne.Do(func() {
			u.setBusy(false, "")
			u.addHistory(sql, res, err)
			if u.detailFor != node {
				return // another master was run in the meantime
			}
			if err != nil {
				u.detail.setMessage(err.Error(), true)
				u.setStatus("Detail failed: " + oneLine(err.Error()))
				if !sess.Alive() {
					u.connectionLost()
				}
				return
			}
			u.detailKey = sql
			u.detail.setResult(sql, res)
			u.setStatus(title + ": " + res.Summary())
		})
	}()
}
