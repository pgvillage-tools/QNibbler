package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/config"
	"QNibbler/internal/pg"
)

func (u *appUI) ensureConnForm() {
	if u.host != nil {
		return
	}
	c := u.cfg.LastConnection
	mk := func(text, placeholder string) *widget.Entry {
		e := widget.NewEntry()
		e.SetText(text)
		e.SetPlaceHolder(placeholder)
		return e
	}
	u.host = mk(c.Host, "localhost")
	u.port = mk(c.Port, "5432")
	u.dbname = mk(c.Database, "postgres")
	u.user = mk(c.User, "postgres")
	u.pass = widget.NewPasswordEntry()
	u.pass.SetPlaceHolder("empty = ~/.pgpass or PGPASSWORD")
	u.ssl = widget.NewSelect(pg.SSLModes, nil)
	u.ssl.SetSelected(c.SSLMode)
}

func (u *appUI) formParams() pg.Params {
	return pg.Params{
		Host:             strings.TrimSpace(u.host.Text),
		Port:             strings.TrimSpace(u.port.Text),
		Database:         strings.TrimSpace(u.dbname.Text),
		User:             strings.TrimSpace(u.user.Text),
		Password:         u.pass.Text,
		SSLMode:          u.ssl.Selected,
		StatementTimeout: time.Duration(u.cfg.StatementTimeoutSeconds) * time.Second,
		ReadOnly:         u.readOnly.Checked,
	}
}

// showLogin opens the connection form: the saved connections on the left,
// the connection details on the right. At startup "Not now" leaves the window
// usable without a connection (to browse and edit queries).
func (u *appUI) showLogin(startup bool) {
	u.ensureConnForm()
	dismiss := "Cancel"
	if startup {
		dismiss = "Not now"
	}
	passItem := widget.NewFormItem("Password", u.pass)
	passItem.HintText = "Not stored. Leave empty to use the password file."
	sslItem := widget.NewFormItem("SSL mode", u.ssl)
	sslItem.HintText = "prefer: encrypted when the server allows it"
	form := widget.NewForm(
		widget.NewFormItem("Host", u.host),
		widget.NewFormItem("Port", u.port),
		widget.NewFormItem("Database", u.dbname),
		widget.NewFormItem("User", u.user),
		passItem,
		sslItem,
	)
	saved := u.newSavedPane(func() { u.w.Canvas().Focus(u.pass) })

	var d dialog.Dialog
	done := false
	connect := func() {
		if done {
			return
		}
		done = true
		d.Hide()
		u.connect(u.formParams(), func() { u.showLogin(startup) })
	}
	cancel := widget.NewButton(dismiss, func() {
		done = true
		d.Hide()
		if !u.connected() {
			u.setStatus("Not connected: the query tree can be browsed; Connect… to run queries")
		}
	})
	ok := widget.NewButtonWithIcon("Connect", theme.LoginIcon(), connect)
	ok.Importance = widget.HighImportance
	u.pass.OnSubmitted = func(string) { connect() }

	split := container.NewHSplit(saved.box, container.NewVScroll(form))
	split.Offset = 0.34
	content := container.NewBorder(nil,
		container.NewVBox(widget.NewSeparator(), container.NewHBox(layout.NewSpacer(), cancel, ok)),
		nil, nil, split)
	d = dialog.NewCustomWithoutButtons("Connect to PostgreSQL", content, u.w)
	d.Resize(fyne.NewSize(820, 470))
	d.Show()
	if u.host.Text == "" {
		u.w.Canvas().Focus(u.host)
	} else {
		u.w.Canvas().Focus(u.pass)
	}
}

// connect opens a session. On failure it shows the error and calls retry.
func (u *appUI) connect(p pg.Params, retry func()) {
	prof := u.profileFor(p)
	if prof != nil && prof.Production {
		p.ReadOnly = true // a production server is always read-only
	}
	bar := widget.NewProgressBarInfinite()
	wait := dialog.NewCustomWithoutButtons("Connecting…", container.NewVBox(widget.NewLabel(p.Label()), bar), u.w)
	wait.Show()
	u.setStatus("Connecting to " + p.Label() + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sess, err := pg.Connect(ctx, p)
		fyne.Do(func() {
			wait.Hide()
			if err != nil {
				u.setStatus("Connection failed")
				e := dialog.NewError(fmt.Errorf("connection to %s failed:\n\n%v", p.Label(), err), u.w)
				if retry != nil {
					e.SetOnClosed(retry)
				}
				e.Show()
				return
			}
			old := u.sess
			u.sess = sess
			if old != nil {
				u.closePulse() // the pulse watched the previous server
				u.closeLockTree()
				u.closeStorage()
				go old.Close(context.Background())
			}
			u.cfg.LastConnection = config.Connection{Host: p.Host, Port: p.Port, User: p.User, Database: p.Database, SSLMode: p.SSLMode}
			u.saveSettings()
			u.applyProfile(prof)
			u.refreshButtons()
			u.setStatus(fmt.Sprintf("Connected to %s (PostgreSQL %s)", p.Label(), sess.ServerVersion()))
		})
	}()
}

func (u *appUI) updateConnLabel() {
	if !u.connected() {
		u.connLabel.Importance = widget.MediumImportance
		u.connLabel.SetText("Not connected")
		return
	}
	p := u.sess.Params()
	mode := "read-only"
	if !u.sess.ReadOnly() {
		mode = "WRITABLE"
	}
	label := fmt.Sprintf("%s · PostgreSQL %s · %s", p.Label(), u.sess.ServerVersion(), mode)
	u.connLabel.Importance = widget.MediumImportance
	if u.connProfile != nil {
		label = u.connProfile.Name + " · " + label
		if u.connProfile.Production {
			label = "PRODUCTION " + label
			u.connLabel.Importance = widget.DangerImportance
		}
	}
	u.connLabel.SetText(label)
}

func (u *appUI) toggleConnection() {
	if u.connected() {
		u.disconnect()
	} else {
		u.showLogin(false)
	}
}

func (u *appUI) disconnect() {
	if u.sess == nil {
		return
	}
	u.autoRefreshOff("")
	u.closePulse()
	u.closeLockTree()
	u.closeStorage()
	old := u.sess
	u.sess = nil
	go old.Close(context.Background())
	u.applyProfile(nil)
	u.refreshButtons()
	u.setStatus("Disconnected")
}

// connectionLost offers to reconnect with the same settings.
func (u *appUI) connectionLost() {
	u.autoRefreshOff("")
	u.closePulse()
	u.closeLockTree()
	u.closeStorage()
	if u.sess == nil {
		return
	}
	p := u.sess.Params()
	u.sess = nil
	u.applyProfile(nil)
	u.refreshButtons()
	dialog.ShowConfirm("Connection lost",
		"The connection to "+p.Label()+" was closed (server restart, network, or a terminated session).\n\nReconnect?",
		func(ok bool) {
			if ok {
				p.ReadOnly = u.readOnly.Checked
				u.connect(p, func() { u.showLogin(false) })
			}
		}, u.w)
}

// onReadOnlyForce switches the session to read-only (a production server).
func (u *appUI) onReadOnlyForce() {
	sess := u.sess
	go func() {
		err := sess.SetReadOnly(context.Background(), true)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("switching to read-only failed: %v", err), u.w)
			}
			u.updateConnLabel()
		})
	}()
}

// onReadOnly switches the session (and the default for new sessions).
func (u *appUI) onReadOnly(on bool) {
	if u.suppress {
		return
	}
	if !on && u.isProduction() && u.connected() {
		u.suppress = true
		u.readOnly.SetChecked(true)
		u.suppress = false
		u.setStatus("A production server is always read-only")
		return
	}
	u.cfg.AllowWrites = !on
	u.saveSettings()
	if !u.connected() {
		return
	}
	sess := u.sess
	go func() {
		err := sess.SetReadOnly(context.Background(), on) // waits for a running statement
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("switching read-only mode failed: %v", err), u.w)
				u.suppress = true
				u.readOnly.SetChecked(sess.ReadOnly())
				u.suppress = false
			} else if on {
				u.setStatus("Read-only: the session refuses changes to data")
			} else {
				u.setStatus("Writable: statements that change things still ask for confirmation")
			}
			u.updateConnLabel()
		})
	}()
}
