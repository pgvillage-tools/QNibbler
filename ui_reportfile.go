package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"QNibbler/internal/report"
)

// Export… in the Report builder: the report with a copy of every query it
// uses, as one .qnr file for QNReporter (weekly reports on a server). The
// queries are numbered inside the file; the library's own numbers stay here.
// Import… takes such a file back in: the report into reports.json, every
// query copied into a new folder of your own query library.

func (b *reportBuilder) export() {
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	if b.cur == nil {
		return
	}
	sp := b.cur
	bundle, left := report.Export(sp, b.u.reportLookup(), "QNibbler "+shortVersion(), time.Now())
	if len(bundle.Queries) == 0 {
		dialog.ShowError(fmt.Errorf("%q has no query that can run in a report, so there is nothing to export.%s",
			sp.Title, leftText(left)), b.w)
		return
	}
	d := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, b.w)
			return
		}
		if wc == nil {
			return
		}
		werr := bundle.Write(wc)
		if cerr := wc.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			dialog.ShowError(werr, b.w)
			return
		}
		b.status.SetText(fmt.Sprintf("Exported %q with %s to %s", sp.Title,
			countWord(len(bundle.Queries), "query", "queries"), shortPath(wc.URI().Path())))
		if len(left) > 0 {
			dialog.ShowInformation("Left out of the export",
				"These cannot run in a report and are not in the file:"+leftText(left), b.w)
		}
	}, b.w)
	d.SetFileName(safeFileName(sp.Title) + report.BundleExt)
	d.SetFilter(storage.NewExtensionFileFilter([]string{report.BundleExt}))
	d.Resize(fyne.NewSize(800, 560))
	d.Show()
}

// leftText lists what an export left out, one line each.
func leftText(left []report.Left) string {
	var b strings.Builder
	for _, l := range left {
		fmt.Fprintf(&b, "\n• %s / %s: %s", l.Chapter, l.Title, l.Why)
	}
	return b.String()
}

// importFile asks for a .qnr file and imports it.
func (b *reportBuilder) importFile() {
	if err := b.save(); err != nil {
		b.showErr(err)
		return
	}
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, b.w)
			return
		}
		if r == nil {
			return
		}
		path := r.URI().Path()
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			dialog.ShowError(err, b.w)
			return
		}
		bundle, err := report.ParseBundle(data)
		if err != nil {
			dialog.ShowError(fmt.Errorf("%s: %w", shortPath(path), err), b.w)
			return
		}
		// the copies go into your own library: without a query file yet, this starts one
		b.u.ensureEditableIn(b.w, func() { b.doImport(bundle, path) })
	}, b.w)
	d.SetFilter(storage.NewExtensionFileFilter([]string{report.BundleExt}))
	d.Resize(fyne.NewSize(800, 560))
	d.Show()
}

// doImport copies the queries, saves the library, adds the report and says what it did.
func (b *reportBuilder) doImport(bundle *report.Bundle, path string) {
	var titles []string
	for _, sp := range b.all {
		titles = append(titles, sp.Title)
	}
	im, err := bundle.Import(b.u.lib, titles)
	if err != nil {
		dialog.ShowError(err, b.w)
		return
	}
	b.u.libraryChanged(im.Folder)
	b.addSpec(im.Report)
	b.status.SetText(fmt.Sprintf("Imported %q with %s", im.Report.Title, countWord(im.Queries, "query", "queries")))
	dialog.ShowInformation("Report imported", importText(bundle, im, path), b.w)
}

// importText is the summary of an import.
func importText(bundle *report.Bundle, im *report.Imported, path string) string {
	var s strings.Builder
	fmt.Fprintf(&s, "From %s", shortPath(path))
	if bundle.Generator != "" {
		fmt.Fprintf(&s, ", made by %s", bundle.Generator)
	}
	if t, err := time.Parse(time.RFC3339, bundle.Exported); err == nil {
		fmt.Fprintf(&s, " on %s", t.Format("2006-01-02 15:04"))
	}
	fmt.Fprintf(&s, ".\n\nReport: %s, %s, %s.", im.Report.Title,
		countWord(len(im.Report.Chapters), "chapter", "chapters"), countWord(im.Report.QueryCount(), "entry", "entries"))
	if im.Report.Title != bundle.Report.Title {
		fmt.Fprintf(&s, "\n(%q already exists, so it got a new title.)", bundle.Report.Title)
	}
	fmt.Fprintf(&s, "\n\nQueries: %s copied into the folder %q of your query library, with numbers of "+
		"your own. They are copies, never linked to queries you already have: change or "+
		"delete them there as you like; the report uses these copies.",
		countWord(im.Queries, "query", "queries"), im.Folder.Name)
	return s.String()
}
