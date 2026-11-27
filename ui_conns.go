package main

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/connlist"
	"QNibbler/internal/pg"
)

// Saved connections: connections.json in the data folder (no passwords).
// The connect form can fill itself from one and save the typed details as
// one. A connection to a saved server gets its colour (a strip under the
// toolbar, its name in the status bar); a production server is always
// read-only and is named in the window title.

const connectionsFile = "connections.json"

func (u *appUI) loadConns() {
	l, err := connlist.Load(filepath.Join(u.data.Dir, connectionsFile), u.data.FilePerm())
	if err != nil {
		u.setStatus("Saved connections could not be read: " + err.Error())
	}
	u.conns = l
}

// newConnStrip is the colour strip under the toolbar. It is always there
// (transparent without a colour), so showing a colour never changes the layout.
func (u *appUI) newConnStrip() fyne.CanvasObject {
	u.connStrip = canvas.NewRectangle(color.Transparent)
	u.connStrip.SetMinSize(fyne.NewSize(0, 6))
	return u.connStrip
}

func (u *appUI) formConn() connlist.Conn {
	return connlist.Conn{
		Host: strings.TrimSpace(u.host.Text), Port: strings.TrimSpace(u.port.Text),
		Database: strings.TrimSpace(u.dbname.Text), User: strings.TrimSpace(u.user.Text),
		SSLMode: u.ssl.Selected,
	}
}

// savedPane is the left pane of the connect form: the saved connections as a
// list (colour, name, production), with Save as… and Delete under it. Picking
// one fills the form on the right.
type savedPane struct {
	u      *appUI
	names  []string
	list   *widget.List
	box    fyne.CanvasObject
	empty  *widget.Label
	sel    string // the selected name ("" = none)
	onPick func() // after a pick: the form was filled (e.g. focus the password)
}

func (u *appUI) newSavedPane(onPick func()) *savedPane {
	p := &savedPane{u: u, names: u.conns.Names(), onPick: onPick}
	p.list = widget.NewList(
		func() int { return len(p.names) },
		func() fyne.CanvasObject {
			dot := canvas.NewRectangle(color.Transparent)
			dot.SetMinSize(fyne.NewSize(12, 12))
			dot.CornerRadius = 3
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return container.NewBorder(nil, nil, container.NewCenter(dot), nil, l)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			c := o.(*fyne.Container)
			l := c.Objects[0].(*widget.Label)
			dot := c.Objects[1].(*fyne.Container).Objects[0].(*canvas.Rectangle)
			conn, _ := u.conns.Get(p.names[i])
			dot.FillColor = color.Transparent
			dot.StrokeWidth = 1
			dot.StrokeColor = themeColor(theme.ColorNameDisabled)
			if rgb, ok := conn.RGB(); ok {
				dot.FillColor, dot.StrokeWidth = rgb, 0
			}
			dot.Refresh()
			text := conn.Name
			l.TextStyle = fyne.TextStyle{}
			if conn.Production {
				text += "  (production)"
				l.TextStyle = fyne.TextStyle{Bold: true}
			}
			l.SetText(text)
		})
	p.list.OnSelected = func(i widget.ListItemID) {
		if i < 0 || i >= len(p.names) {
			return
		}
		p.sel = p.names[i]
		c, ok := u.conns.Get(p.sel)
		if !ok {
			return
		}
		u.chosenConn = c.Name
		u.host.SetText(c.Host)
		u.port.SetText(c.Port)
		u.dbname.SetText(c.Database)
		u.user.SetText(c.User)
		if c.SSLMode != "" {
			u.ssl.SetSelected(c.SSLMode)
		}
		u.pass.SetText("")
		if p.onPick != nil {
			p.onPick()
		}
	}
	p.empty = widget.NewLabel("No saved connections yet.\nFill in the form and press Save as… to keep it here.")
	p.empty.Wrapping = fyne.TextWrapWord
	p.empty.Importance = widget.LowImportance

	save := widget.NewButtonWithIcon("Save as…", theme.DocumentSaveIcon(), func() { u.saveConnDialog(p) })
	del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { p.deleteSelected() })
	title := widget.NewLabelWithStyle("Saved connections", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	hint := widget.NewLabel("Shared by every user of this computer; never holds a password.")
	hint.Wrapping = fyne.TextWrapWord
	hint.Importance = widget.LowImportance
	p.box = container.NewBorder(title, container.NewVBox(hint, container.NewHBox(save, del)), nil, nil,
		container.NewStack(p.list, p.empty))
	p.refresh("")
	// select the connection the form is filled with (the one chosen last time first)
	if c, ok := u.conns.Get(u.chosenConn); ok && c.Same(u.formConn()) {
		p.selectName(c.Name, false)
	} else if c, ok := u.conns.Find(u.formConn()); ok {
		p.selectName(c.Name, false)
	}
	return p
}

// refresh reloads the names; keep is selected afterwards (if it exists).
func (p *savedPane) refresh(keep string) {
	p.names = p.u.conns.Names()
	p.list.UnselectAll()
	p.sel = ""
	p.list.Refresh()
	if len(p.names) == 0 {
		p.empty.Show()
	} else {
		p.empty.Hide()
	}
	if keep != "" {
		p.selectName(keep, false)
	}
}

// selectName marks a saved connection; fill = also fill the form.
func (p *savedPane) selectName(name string, fill bool) {
	for i, n := range p.names {
		if n == name {
			if !fill {
				h := p.list.OnSelected
				p.list.OnSelected = nil
				p.list.Select(i)
				p.list.OnSelected = h
				p.sel = name
			} else {
				p.list.Select(i)
			}
			p.list.ScrollTo(i)
			return
		}
	}
}

func (p *savedPane) deleteSelected() {
	u, name := p.u, p.sel
	if name == "" {
		u.setStatus("Pick a saved connection in the list first")
		return
	}
	dialog.ShowConfirm("Delete saved connection", fmt.Sprintf("Delete %q from the saved connections?\n(For every user of QNibbler on this computer.)", name),
		func(ok bool) {
			if !ok {
				return
			}
			if err := u.conns.Delete(name); err != nil {
				dialog.ShowError(err, u.w)
				return
			}
			p.refresh("")
			u.reapplyProfile()
		}, u.w)
}

// saveConnDialog saves the details typed in the connect form under a name
// (prefilled with the selected saved connection).
func (u *appUI) saveConnDialog(p *savedPane) {
	c := u.formConn()
	name := widget.NewEntry()
	colour := widget.NewSelect(connlist.ColorNames(), nil)
	colour.SetSelected("none")
	prod := widget.NewCheck("Production: always read-only, named in the window title", nil)
	if old, ok := u.conns.Get(p.sel); ok {
		name.SetText(old.Name)
		if old.Color != "" {
			colour.SetSelected(old.Color)
		}
		prod.SetChecked(old.Production)
	}
	name.SetPlaceHolder("e.g. Production, Test, Acceptance")
	d := dialog.NewForm("Save connection", "Save", "Cancel",
		[]*widget.FormItem{
			widget.NewFormItem("Name", name),
			widget.NewFormItem("Colour", colour),
			widget.NewFormItem("", prod),
			widget.NewFormItem("Server", widget.NewLabel(fmt.Sprintf("%s@%s:%s/%s (sslmode %s)", c.User, orDefault(c.Host, "localhost"), orDefault(c.Port, "5432"), c.Database, orDefault(c.SSLMode, "prefer")))),
		},
		func(ok bool) {
			if !ok {
				return
			}
			c.Name, c.Color, c.Production = strings.TrimSpace(name.Text), colour.Selected, prod.Checked
			put := func() {
				if err := u.conns.Put(c); err != nil {
					dialog.ShowError(err, u.w)
					return
				}
				u.chosenConn = c.Name
				p.refresh(c.Name)
				u.setStatus("Saved connection " + c.Name)
				u.reapplyProfile()
			}
			if old, exists := u.conns.Get(c.Name); exists && !old.Same(c) {
				dialog.ShowConfirm("Replace saved connection",
					fmt.Sprintf("%q already exists for another server. Replace it?", old.Name),
					func(yes bool) {
						if yes {
							put()
						}
					}, u.w)
				return
			}
			put()
		}, u.w)
	d.Resize(fyne.NewSize(520, 320))
	d.Show()
	u.w.Canvas().Focus(name)
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// profileFor finds the saved connection for the details of p (nil if none):
// the one chosen in the connect form when it still goes to that server
// (several saved connections may share a server), otherwise the first one
// for that server (details typed by hand).
func (u *appUI) profileFor(p pg.Params) *connlist.Conn {
	if u.conns == nil {
		return nil
	}
	target := connlist.Conn{Host: p.Host, Port: p.Port, Database: p.Database, User: p.User}
	if c, ok := u.conns.Get(u.chosenConn); ok && c.Same(target) {
		return &c
	}
	c, ok := u.conns.Find(target)
	if !ok {
		return nil
	}
	return &c
}

// applyProfile shows the colour and name of the connected server; a
// production server keeps the session read-only.
func (u *appUI) applyProfile(c *connlist.Conn) {
	u.connProfile = c
	if u.baseTitle == "" {
		u.baseTitle = u.w.Title()
	}
	title := u.baseTitle
	if rgb, ok := colourOf(c); ok {
		u.connStrip.FillColor = rgb
	} else {
		u.connStrip.FillColor = color.Transparent
	}
	u.connStrip.Refresh()
	if c != nil && c.Production {
		title = fmt.Sprintf("PRODUCTION: %s — %s", c.Name, u.baseTitle)
		u.suppress = true
		u.readOnly.SetChecked(true)
		u.suppress = false
		u.readOnly.Disable()
	} else {
		u.readOnly.Enable()
	}
	u.w.SetTitle(title)
	u.updateConnLabel()
}

func colourOf(c *connlist.Conn) (color.NRGBA, bool) {
	if c == nil {
		return color.NRGBA{}, false
	}
	return c.RGB()
}

// reapplyProfile updates colour, name and production mode of the current
// session after the saved connections changed (saved, changed, deleted).
func (u *appUI) reapplyProfile() {
	if !u.connected() {
		return
	}
	prof := u.profileFor(u.sess.Params())
	wasProd := u.isProduction()
	u.applyProfile(prof)
	if prof != nil && prof.Production && !wasProd && !u.sess.ReadOnly() {
		u.onReadOnlyForce() // a server that just became production goes read-only now
	}
}

func (u *appUI) isProduction() bool { return u.connProfile != nil && u.connProfile.Production }
