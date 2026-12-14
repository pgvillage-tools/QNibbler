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

// The Advisor: a quick check-up of the server. It runs every query of the
// library that has a status rule (your own and the built-in ones, own first;
// the same SQL only once) and lists what it sees: "I see this, so look at
// that", each with a button that opens the query to look further (the
// query's "see"), or else the query itself.

// advisorDefinition: the queries with a status rule, a chapter per top folder.
func advisorDefinition(libs ...*querylib.Library) (*report.Definition, int) {
	out := &report.Definition{Title: "Advisor"}
	n := 0
	seenLib := map[*querylib.Library]bool{}
	seenSQL := map[string]bool{}
	chapter := map[string]int{}
	for li, lib := range libs {
		if lib == nil || seenLib[lib] {
			continue
		}
		seenLib[lib] = true
		look := report.Libraries(lib, nil)
		if li > 0 && libs[0] != nil && libs[0].Source != querylib.BuiltinSource {
			look = report.Libraries(libs[0], lib) // paths with "Built-in / "
		}
		for _, top := range lib.Roots {
			var walk func(q *querylib.Node)
			walk = func(q *querylib.Node) {
				if q.IsFolder() {
					for _, c := range q.Children {
						walk(c)
					}
					return
				}
				key := strings.Join(strings.Fields(strings.ToLower(q.SQL)), " ")
				if q.Status == nil || q.Status.IsEmpty() || key == "" || seenSQL[key] || q.QueryID == 0 {
					return
				}
				seenSQL[key] = true
				d := report.Build(&report.Spec{Title: "Advisor", Chapters: []*report.Chapter{{Title: top.Name,
					Queries: []*report.Entry{{Query: q.QueryID}}}}}, look)
				c := d.Groups[0].Checks[0]
				if c.Problem != "" || c.Query != q {
					return // a query with parameters, or another query with the same number
				}
				i, ok := chapter[top.Name]
				if !ok {
					i = len(out.Groups)
					chapter[top.Name] = i
					out.Groups = append(out.Groups, report.Group{ID: fmt.Sprintf("g%d", i), Title: top.Name})
				}
				out.Groups[i].Checks = append(out.Groups[i].Checks, c)
				n++
			}
			walk(top)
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
	def, total := advisorDefinition(u.lib, u.builtin)
	if total == 0 {
		dialog.ShowInformation("Advisor", "No query in the library has a status rule, so there is nothing to advise on.", u.w)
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
			// the arrow in its own column, so every line of the advice lines up
			adv := widget.NewLabel(f.Advice)
			adv.Wrapping = fyne.TextWrapWord
			arrow := widget.NewLabel("→")
			rows.Add(container.NewBorder(nil, nil, container.NewVBox(arrow), nil, adv))
		}
		target := f.Check.SeeQuery
		if target == nil {
			target = f.Check.Query
		}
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

// lookAt opens the query that belongs to a finding: the query to look
// further, or the query itself; else the check's SQL in the editor.
func (u *appUI) lookAt(f report.CheckResult, target *querylib.Node) {
	if target != nil && (u.lib.Get(target.ID()) == target || u.isBuiltin(target)) {
		u.reveal(target)
		u.openQuery(target)
		return
	}
	u.current = nil
	u.tree.UnselectAll()
	u.editor.SetText(f.Check.SQL)
	u.queryTitle.SetText(f.Check.Title)
	u.queryDesc.SetText(f.Check.Explain)
	u.runSQL(f.Check.SQL, nil, false)
}
