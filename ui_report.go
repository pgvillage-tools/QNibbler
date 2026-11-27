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
	checks := "built-in checks"
	if f := u.checksFile(); f != "" {
		checks = shortPath(f)
	}
	info := widget.NewLabel("Checks: " + checks + "\n(File > Edit report checks… to make your own.)")
	info.Wrapping = fyne.TextWrapWord
	fileItem := widget.NewFormItem("Report file", container.NewBorder(nil, nil, nil, browse, file))
	d := dialog.NewForm("Database health report", "Generate", "Cancel",
		[]*widget.FormItem{fileItem, widget.NewFormItem("", open), widget.NewFormItem("", info)},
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
			u.cfg.DefaultReport = path
			u.saveSettings()
			u.generateReport(path, open.Checked)
		}, u.w)
	d.Resize(fyne.NewSize(640, 300))
	d.Show()
}

func (u *appUI) generateReport(path string, openIt bool) {
	def, err := report.LoadDefinition(u.checksFile())
	if err != nil {
		dialog.ShowError(err, u.w)
		return
	}
	sess := u.sess
	ctx, cancel := context.WithCancel(context.Background())
	u.stopReport = cancel
	u.setBusy(true, "Health report: starting…")
	meta := report.Meta{Connection: sess.Params().Redacted(), ReporterVersion: shortVersion()}
	go func() {
		defer cancel()
		rep := report.Run(ctx, sess, def, meta, func(done, total int, title string) {
			fyne.Do(func() {
				if title != "" {
					u.setStatus(fmt.Sprintf("Health report %d/%d: %s", done+1, total, title))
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
			summary := fmt.Sprintf("%s: %d critical, %d warnings, %d failed, %d passed",
				rep.Overall(), rep.Count(report.Crit), rep.Count(report.Warn), rep.Count(report.Error), rep.Count(report.OK))
			if cancelled {
				summary = "Cancelled – the checks done so far are in the report. " + summary
			}
			u.setStatus("Report written to " + path + " · " + summary)
			if openIt {
				u.openFile(path)
			} else {
				dialog.ShowInformation("Health report", "Report written to\n"+path+"\n\n"+summary, u.w)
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
