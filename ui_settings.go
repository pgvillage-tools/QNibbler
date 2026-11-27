package main

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"
)

func (u *appUI) showSettings() {
	queryFile := widget.NewEntry()
	queryFile.SetText(u.cfg.QueryFile)
	queryFile.SetPlaceHolder("empty = shared: " + shortPath(u.data.QueryFile()))
	checksFile := widget.NewEntry()
	checksFile.SetText(u.cfg.ReportChecksFile)
	checksFile.SetPlaceHolder("empty = " + shortPath(u.data.ChecksFile()) + " or built-in")
	reportFile := widget.NewEntry()
	reportFile.SetText(u.cfg.DefaultReport)
	maxRows := widget.NewEntry()
	maxRows.SetText(strconv.Itoa(u.cfg.MaxRows))
	timeout := widget.NewEntry()
	timeout.SetText(strconv.Itoa(u.cfg.StatementTimeoutSeconds))

	pick := func(target *widget.Entry) *widget.Button {
		return widget.NewButton("Browse…", func() {
			d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
				if err != nil || r == nil {
					return
				}
				target.SetText(r.URI().Path())
				r.Close()
			}, u.w)
			d.SetFilter(storage.NewExtensionFileFilter([]string{".json"}))
			d.Resize(fyne.NewSize(800, 560))
			d.Show()
		})
	}
	withBrowse := func(e *widget.Entry) fyne.CanvasObject {
		return container.NewBorder(nil, nil, nil, pick(e), e)
	}
	rowsItem := widget.NewFormItem("Row limit", maxRows)
	rowsItem.HintText = "Most rows kept in the grid; the rest are counted"
	timeoutItem := widget.NewFormItem("Statement timeout (s)", timeout)
	timeoutItem.HintText = "Server stops statements after this long; 0 = never. Applies to new connections"

	d := dialog.NewForm("Settings", "Save", "Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Query file", withBrowse(queryFile)),
			widget.NewFormItem("Report checks", withBrowse(checksFile)),
			widget.NewFormItem("Default report", reportFile),
			rowsItem,
			timeoutItem,
		},
		func(ok bool) {
			if !ok {
				return
			}
			rows, err1 := strconv.Atoi(strings.TrimSpace(maxRows.Text))
			secs, err2 := strconv.Atoi(strings.TrimSpace(timeout.Text))
			if err1 != nil || rows < 1 || rows > 1000000 {
				dialog.ShowError(fmt.Errorf("row limit must be a number from 1 to 1,000,000"), u.w)
				return
			}
			if err2 != nil || secs < 0 {
				dialog.ShowError(fmt.Errorf("statement timeout must be 0 or more seconds"), u.w)
				return
			}
			oldQueries := u.cfg.QueryFile
			u.cfg.QueryFile = strings.TrimSpace(queryFile.Text)
			u.cfg.ReportChecksFile = strings.TrimSpace(checksFile.Text)
			u.cfg.DefaultReport = strings.TrimSpace(reportFile.Text)
			u.cfg.MaxRows = rows
			u.cfg.StatementTimeoutSeconds = secs
			u.saveSettings()
			if u.cfg.QueryFile != oldQueries {
				u.setQueryFile(u.cfg.QueryFile)
			} else {
				u.setStatus("Settings saved")
			}
		}, u.w)
	d.Resize(fyne.NewSize(720, 440))
	d.Show()
}
