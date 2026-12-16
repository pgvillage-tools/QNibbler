package main

import (
	"fmt"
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
