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

	"QNibbler/internal/config"
)

func (u *appUI) showSettings() {
	queryFile := widget.NewEntry()
	queryFile.SetText(u.cfg.QueryFile)
	queryFile.SetPlaceHolder("empty = shared: " + shortPath(u.data.QueryFile()))
	reportFile := widget.NewEntry()
	reportFile.SetText(u.cfg.DefaultReport)
	maxRows := widget.NewEntry()
	maxRows.SetText(strconv.Itoa(u.cfg.MaxRows))
	timeout := widget.NewEntry()
	timeout.SetText(strconv.Itoa(u.cfg.StatementTimeoutSeconds))

	// Storage: the colouring at start and the limits of the index share
	colourAtStart := widget.NewSelect([]string{colourDead, colourIndex}, nil)
	if u.cfg.StorageByIndexAtStart() {
		colourAtStart.SetSelected(colourIndex)
	} else {
		colourAtStart.SetSelected(colourDead)
	}
	idxWarn := widget.NewEntry()
	idxWarn.SetText(strconv.Itoa(u.cfg.IndexWarnPct))
	idxCrit := widget.NewEntry()
	idxCrit.SetText(strconv.Itoa(u.cfg.IndexCritPct))
	idxMin := widget.NewEntry()
	idxMin.SetText(strconv.Itoa(u.cfg.IndexMinMB))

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

	colourItem := widget.NewFormItem("Storage colour", colourAtStart)
	colourItem.HintText = "What colours the Storage treemap when it opens; dead rows: orange from 10 %, red from 20 % (fixed)"
	warnItem := widget.NewFormItem("Index share warning (%)", idxWarn)
	warnItem.HintText = "Orange from this share of a table's size in indexes"
	critItem := widget.NewFormItem("Index share critical (%)", idxCrit)
	critItem.HintText = "Red from this share; above the warning, 1 to 99"
	minItem := widget.NewFormItem("Index share from (MB)", idxMin)
	minItem.HintText = "Tables smaller than this stay green by index share; 0 = every table"

	d := dialog.NewForm("Settings", "Save", "Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Query file", withBrowse(queryFile)),
			widget.NewFormItem("Default report", reportFile),
			rowsItem,
			timeoutItem,
			colourItem,
			warnItem,
			critItem,
			minItem,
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
			warn, errW := strconv.Atoi(strings.TrimSpace(idxWarn.Text))
			crit, errC := strconv.Atoi(strings.TrimSpace(idxCrit.Text))
			minMB, errM := strconv.Atoi(strings.TrimSpace(idxMin.Text))
			if errW != nil || errC != nil || errM != nil {
				dialog.ShowError(fmt.Errorf("the index share limits and the size must be whole numbers"), u.w)
				return
			}
			if err := config.CheckIndexLimits(warn, crit, minMB); err != nil {
				dialog.ShowError(err, u.w)
				return
			}
			oldQueries := u.cfg.QueryFile
			u.cfg.QueryFile = strings.TrimSpace(queryFile.Text)
			u.cfg.DefaultReport = strings.TrimSpace(reportFile.Text)
			u.cfg.MaxRows = rows
			u.cfg.StatementTimeoutSeconds = secs
			u.cfg.StorageColour = config.StorageByDead
			if colourAtStart.Selected == colourIndex {
				u.cfg.StorageColour = config.StorageByIndex
			}
			u.cfg.IndexWarnPct, u.cfg.IndexCritPct, u.cfg.IndexMinMB = warn, crit, minMB
			u.saveSettings()
			if u.storage != nil {
				u.storage.settingsChanged() // new limits; the window keeps its colouring
			}
			if u.cfg.QueryFile != oldQueries {
				u.setQueryFile(u.cfg.QueryFile)
			} else {
				u.setStatus("Settings saved")
			}
		}, u.w)
	d.Resize(fyne.NewSize(760, 680))
	d.Show()
}
