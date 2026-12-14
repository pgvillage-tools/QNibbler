package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/report"
)

// errNoSession is shown when an action needs a connection.
var errNoSession = errors.New("not connected: connect to a database first (Database > Connect)")

func (u *appUI) showReportDialog() {
	if u.builder != nil { // pending changes in the Report builder go to the file first
		if err := u.builder.save(); err != nil && !errors.Is(err, errKeepOpen) {
			dialog.ShowError(err, u.w)
			return
		}
	}
	if !u.connected() {
		dialog.ShowError(errNoSession, u.w)
		return
	}
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	file := widget.NewEntry()
	file.SetText(u.cfg.DefaultReport)
	browse := widget.NewButton("Browse…", func() {
		d := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
			if err != nil || wc == nil {
				return
			}
			file.SetText(wc.URI().Path())
			wc.Close() // the report itself is written later
		}, u.w)
		d.SetFileName(filepath.Base(file.Text))
		d.Resize(fyne.NewSize(800, 560))
		d.Show()
	})
	open := widget.NewCheck("Open in the browser when done", nil)
	open.SetChecked(true)

	// the reports: built-in first, then your own
	choices, specs := u.reportChoices()
	pick := widget.NewSelect(choices, nil)
	pick.SetSelected(choices[0])
	for _, c := range choices {
		if c == u.cfg.LastReport {
			pick.SetSelected(c)
		}
	}
	var d dialog.Dialog
	builder := widget.NewButton("Report builder…", func() {
		d.Hide()
		u.openReportBuilder()
	})
	info := widget.NewLabel("Make your own reports with Report > Report builder…: chapters of queries from the library.")
	info.Wrapping = fyne.TextWrapWord
	fileItem := widget.NewFormItem("Report file", container.NewBorder(nil, nil, nil, browse, file))
	d = dialog.NewForm("Database health report", "Generate", "Cancel",
		[]*widget.FormItem{widget.NewFormItem("Report", container.NewBorder(nil, nil, nil, builder, pick)),
			fileItem, widget.NewFormItem("", open), widget.NewFormItem("", info)},
		func(ok bool) {
			if !ok {
				return
			}
			path := strings.TrimSpace(file.Text)
			if path == "" {
				dialog.ShowError(fmt.Errorf("give a file name for the report"), u.w)
				return
			}
			if !strings.HasSuffix(strings.ToLower(path), ".html") && !strings.HasSuffix(strings.ToLower(path), ".htm") {
				path += ".html"
			}
			sp := specs[pick.SelectedIndex()]
			u.cfg.DefaultReport = path
			u.cfg.LastReport = pick.Selected
			u.saveSettings()
			u.generateReport(sp, path, open.Checked)
		}, u.w)
	d.Resize(fyne.NewSize(680, 340))
	d.Show()
}

// reportChoices: the names for a report picker and the reports behind them,
// the built-in ones first ("Health report (built-in)").
func (u *appUI) reportChoices() ([]string, []*report.Spec) {
	var names []string
	var specs []*report.Spec
	for _, sp := range report.Templates() {
		names = append(names, sp.Title+" (built-in)")
		specs = append(specs, sp)
	}
	if own := u.loadReports(); own != nil {
		seen := map[string]int{}
		for _, sp := range own.Reports {
			name := sp.Title
			if seen[name]++; seen[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, seen[name])
			}
			names = append(names, name)
			specs = append(specs, sp)
		}
	}
	return names, specs
}

func (u *appUI) generateReport(sp *report.Spec, path string, openIt bool) {
	if !u.connected() {
		dialog.ShowError(errNoSession, u.w)
		return
	}
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	def := report.Build(sp, u.reportLookup())
	if def.CheckCount() == 0 {
		dialog.ShowInformation("Health report", "The report \""+sp.Title+"\" has no queries yet: add them in the Report builder.", u.w)
		return
	}
	sess := u.sess
	ctx, cancel := context.WithCancel(context.Background())
	u.stopReport = cancel
	u.setBusy(true, sp.Title+": starting…")
	meta := report.Meta{Connection: sess.Params().Redacted(), ReporterVersion: shortVersion()}
	go func() {
		defer cancel()
		rep := report.Run(ctx, sess, def, meta, func(done, total int, title string) {
			fyne.Do(func() {
				if title != "" {
					u.setStatus(fmt.Sprintf("%s %d/%d: %s", sp.Title, done+1, total, title))
				}
			})
		})
		werr := report.WriteFile(path, rep)
		cancelled := ctx.Err() != nil
		fyne.Do(func() {
			u.stopReport = nil
			u.setBusy(false, "")
			if !sess.Alive() {
				u.connectionLost()
			}
			if werr != nil {
				dialog.ShowError(fmt.Errorf("writing the report: %v", werr), u.w)
				return
			}
			summary := fmt.Sprintf("%s: %d critical, %s, %d failed, %d passed",
				rep.Overall(), rep.Count(report.Crit), countWord(rep.Count(report.Warn), "warning", "warnings"), rep.Count(report.Error), rep.Count(report.OK))
			if cancelled {
				summary = "Cancelled – the queries done so far are in the report. " + summary
			}
			u.setStatus("Report written to " + path + " · " + summary)
			if openIt {
				u.openFile(path)
			} else {
				dialog.ShowInformation(sp.Title, "Report written to\n"+path+"\n\n"+summary, u.w)
			}
		})
	}()
}

// openFile opens a local file with the system's default program.
func (u *appUI) openFile(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	p := filepath.ToSlash(abs)
	if runtime.GOOS == "windows" {
		p = "/" + p // file:///C:/...
	}
	if err := u.a.OpenURL(&url.URL{Scheme: "file", Path: p}); err != nil {
		dialog.ShowError(fmt.Errorf("could not open %s: %v", path, err), u.w)
	}
}
