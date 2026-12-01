package main

import (
	"context"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/nibbler"
	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
)

// The Advisor: a quick check-up of the server. It runs the health report
// checks that have a status rule (the same SQL, rules and advice) and lists
// what it sees: "I see this, so look at that", each with a button that opens
// the matching query in the tree (the check's "see"), or runs the check's own
// SQL when the library has no such query.

// advisorDefinition: the report checks with a status rule.
func advisorDefinition(def *report.Definition) (*report.Definition, int) {
	out := &report.Definition{Title: "Advisor"}
	n := 0
	for _, g := range def.Groups {
		var keep []report.Check
		for _, c := range g.Checks {
			if c.Rule != nil {
				keep = append(keep, c)
			}
		}
		if len(keep) > 0 {
			out.Groups = append(out.Groups, report.Group{ID: g.ID, Title: g.Title, Checks: keep})
			n += len(keep)
		}
	}
	return out, n
}

func (u *appUI) runAdvisor() {
	if u.busy {
		u.setStatus("Busy: wait for the current statement, or press Stop")
		return
	}
	if !u.connected() {
		u.showLogin(false)
		return
	}
	full, err := report.LoadDefinition(u.checksFile())
	if err != nil {
		dialog.ShowError(err, u.w)
		return
	}
	def, total := advisorDefinition(full)
	if total == 0 {
		dialog.ShowInformation("Advisor", "The report checks have no status rules, so there is nothing to advise on.", u.w)
		return
	}
	sess := u.sess
	ctx, cancel := context.WithCancel(context.Background())
	u.stopReport = cancel
	u.setBusy(true, "Advisor: looking around…")
	meta := report.Meta{Connection: sess.Params().Redacted(), ReporterVersion: shortVersion()}
	go func() {
		defer cancel()
		rep := report.Run(ctx, sess, def, meta, func(done, total int, title string) {
			fyne.Do(func() {
				if title != "" {
					u.setStatus(fmt.Sprintf("Advisor %d/%d: %s", done+1, total, title))
				}
			})
		})
		cancelled := ctx.Err() != nil
		fyne.Do(func() {
			u.stopReport = nil
			u.setBusy(false, "")
			if !sess.Alive() {
				u.connectionLost()
				return
			}
			if cancelled {
				u.setStatus("Advisor stopped")
				return
			}
			u.showAdvice(rep, total)
		})
	}()
}

func (u *appUI) showAdvice(rep *report.Report, total int) {
	findings := rep.Findings() // critical, error, warning; worst first
	var skipped []string
	for _, g := range rep.Groups {
		for _, c := range g.Checks {
			if c.Status == report.Skipped {
				skipped = append(skipped, c.Check.Title)
			}
		}
	}

	// the Nibbler presents it
	pic := canvas.NewImageFromImage(nibbler.Mascot(nibbler.Idle, 0))
	pic.ScaleMode = canvas.ImageScalePixels
	pic.FillMode = canvas.ImageFillContain
	pic.SetMinSize(fyne.NewSize(nibbler.MascotWidth*4, nibbler.MascotHeight*4))
	var headline string
	switch n := len(findings); n {
	case 0:
		headline = fmt.Sprintf("The Nibbler checked %d things: all looks fine.", total)
		u.mascot.set(nibbler.Hop)
	case 1:
		headline = fmt.Sprintf("The Nibbler checked %d things and noticed 1.", total)
	default:
		headline = fmt.Sprintf("The Nibbler checked %d things and noticed %d.", total, n)
	}
	if len(findings) > 0 && findings[0].Status == report.Crit {
		pic.Image = nibbler.Mascot(nibbler.Shock, 1)
		u.mascot.set(nibbler.Shock)
	}
	title := widget.NewLabelWithStyle(headline, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.Wrapping = fyne.TextWrapWord
	server := widget.NewLabel(rep.Meta.Connection + " · PostgreSQL " + rep.ServerVersion)
	server.Truncation = fyne.TextTruncateEllipsis
	head := container.NewBorder(nil, nil, pic, nil, container.NewVBox(title, server))

	var d dialog.Dialog
	list := container.NewVBox()
	for _, f := range findings {
		f := f
		icon := theme.WarningIcon()
		what := "Warning"
		switch f.Status {
		case report.Crit:
			icon, what = theme.ErrorIcon(), "Critical"
		case report.Error:
			icon, what = theme.InfoIcon(), "Could not check"
		}
		name := widget.NewLabelWithStyle(what+": "+f.Check.Title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
		seen := widget.NewLabel("I see: " + f.Reason)
		seen.Wrapping = fyne.TextWrapWord
		rows := container.NewVBox(name, seen)
		if f.Advice != "" {
			adv := widget.NewLabel("→ " + f.Advice)
			adv.Wrapping = fyne.TextWrapWord
			rows.Add(adv)
		}
		target := u.lib.Locate(f.Check.See)
		label := "Look at it"
		if target != nil {
			label = "Open: " + target.Name
		}
		btn := widget.NewButtonWithIcon(label, theme.NavigateNextIcon(), func() {
			d.Hide()
			u.lookAt(f, target)
		})
		btn.Importance = widget.LowImportance
		rows.Add(container.NewHBox(btn))
		list.Add(container.NewBorder(nil, nil, container.NewVBox(widget.NewIcon(icon)), nil, rows))
		list.Add(widget.NewSeparator())
	}
	if len(findings) == 0 {
		list.Add(widget.NewLabel("No warnings: sessions, vacuum, cache, connections, security settings and replication look fine."))
	}
	if len(skipped) > 0 {
		s := widget.NewLabel(fmt.Sprintf("Not checked (needs more privileges or a newer PostgreSQL): %s.", strings.Join(skipped, ", ")))
		s.Wrapping = fyne.TextWrapWord
		s.Importance = widget.LowImportance
		list.Add(s)
	}

	again := widget.NewButtonWithIcon("Check again", theme.ViewRefreshIcon(), func() {
		d.Hide()
		u.runAdvisor()
	})
	closeBtn := widget.NewButton("Close", func() { d.Hide() })
	closeBtn.Importance = widget.HighImportance
	content := container.NewBorder(container.NewVBox(head, widget.NewSeparator()),
		container.NewHBox(layout.NewSpacer(), again, closeBtn), nil, nil, container.NewVScroll(list))
	d = dialog.NewCustomWithoutButtons("Advisor", content, u.w)
	d.Resize(fyne.NewSize(720, 600))
	d.Show()
	u.setStatus(headline)
}

// lookAt opens the query that belongs to a finding: the library query named
// by the check, or else the check's own SQL in the editor.
func (u *appUI) lookAt(f report.CheckResult, target *querylib.Node) {
	if target != nil {
		u.reveal(target)
		u.openQuery(target)
		return
	}
	if f.Check.See != "" {
		if n := querylib.Starter().Locate(f.Check.See); n != nil {
			u.lookAtPath(f.Check.See)
			return
		}
	}
	u.current = nil
	u.tree.UnselectAll()
	u.editor.SetText(f.Check.SQL)
	u.queryTitle.SetText(f.Check.Title)
	u.queryDesc.SetText(f.Check.Explain)
	u.runSQL(f.Check.SQL, nil, false)
}
