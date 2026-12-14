package main

import (
	"fmt"
	"os"
	"strings"

	"fyne.io/fyne/v2/dialog"

	"QNibbler/internal/datadir"
	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
)

// The data folder (see internal/datadir): one shared folder per computer with
// the query library (queries.json) and the reports of the Report builder
// (reports.json). Personal settings stay in config.json per user.

// initDataDir picks the data folder; called once, before anything is loaded.
func (u *appUI) initDataDir() {
	u.data = datadir.Find()
	if u.data.Shared {
		setSharedUmask() // own new files stay group-writable (Linux, macOS)
	}
	querylib.FileMode = u.data.FilePerm()
	report.SpecsFileMode = u.data.FilePerm()
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// queryFile is the query library in use: the file chosen in the settings, or
// queries.json in the data folder; "" = none yet (built-in starter library).
func (u *appUI) queryFile() string {
	if u.cfg.QueryFile != "" {
		return u.cfg.QueryFile
	}
	if fileExists(u.data.QueryFile()) {
		return u.data.QueryFile()
	}
	return ""
}

// reportsFile is the shared report file (reports.json in the data folder).
func (u *appUI) reportsFile() string { return u.data.ReportsFile() }

// loadReports reads the report file; a broken file is shown and gives nil.
func (u *appUI) loadReports() *report.Specs {
	s, err := report.LoadSpecs(u.reportsFile())
	if err != nil {
		dialog.ShowError(fmt.Errorf("%v\n\nFix or remove the file; its reports are not shown until then.", err), u.w)
		return nil
	}
	return s
}

// reportsLine is the About line: the file and its number of reports.
func (u *appUI) reportsLine() string {
	path := u.reportsFile()
	if !fileExists(path) {
		return path + " (none yet: Report > Report builder…)"
	}
	s, err := report.LoadSpecs(path)
	if err != nil {
		return path + " (cannot be read)"
	}
	return fmt.Sprintf("%s (%d)", path, len(s.Reports))
}

// reportLookup finds library queries by number for a report: own library
// first, then the built-in one.
func (u *appUI) reportLookup() report.Lookup { return report.Libraries(u.lib, u.builtin) }

// startupNotes shows a data-folder warning and offers to move a query file
// from an earlier version into the shared folder; then runs next.
func (u *appUI) startupNotes(next func()) {
	u.setStatus("Data folder: " + u.data.Dir + " (" + u.data.Why + ")")
	if u.data.Migrated != "" {
		u.setStatus("Data folder " + u.data.Dir + ": " + u.data.Migrated)
	}
	offer := func() {
		old := u.cfg.QueryFile
		if !u.data.Shared || old == "" || u.cfg.KeepQueryFile || datadir.SamePath(old, u.data.QueryFile()) ||
			!fileExists(old) || fileExists(u.data.QueryFile()) {
			next()
			return
		}
		d := dialog.NewConfirm("Share the query library",
			"Your query library is "+shortPath(old)+".\n\n"+
				"Copy it to the shared data folder "+u.data.Dir+",\n"+
				"so every user of QNibbler on this computer works with the same queries?\n\n"+
				"The original file stays where it is.",
			func(ok bool) {
				if ok {
					if err := u.data.Copy(old, u.data.QueryFile()); err != nil {
						dialog.ShowError(fmt.Errorf("copying the query library: %v", err), u.w)
					} else {
						u.cfg.QueryFile = ""
						u.saveSettings()
						u.setLibrary(u.loadLibrary(u.queryFile(), false))
						u.setStatus("The query library is now " + u.data.QueryFile() + ", shared by every user")
					}
				} else {
					u.cfg.KeepQueryFile = true
					u.saveSettings()
				}
				next()
			}, u.w)
		d.SetConfirmText("Copy to the data folder")
		d.SetDismissText("Keep it where it is")
		d.Show()
	}
	if u.data.Warning == "" {
		offer()
		return
	}
	d := dialog.NewInformation("Data folder", u.data.Warning+"\n\nUsing "+u.data.Dir+" for now.", u.w)
	d.SetOnClosed(offer)
	d.Show()
}

// dataFolderNote is a line for dialogs about where shared files go.
func (u *appUI) dataFolderNote() string {
	if u.data.Shared {
		return "It is in the shared data folder: every user of QNibbler on this computer uses it."
	}
	return "It is in " + u.data.Dir + " (" + strings.TrimSuffix(u.data.Why, ".") + ")."
}
