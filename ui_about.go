package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"QNibbler/internal/nibbler"
)

// showAbout: the icon, the name and version, the Nibbler eating a nibble
// (an 8-bit animation that runs while the window is open), and where the
// data, library, reports and settings are.
func (u *appUI) showAbout() {
	icon := canvas.NewImageFromResource(appIcon)
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSize(72, 72))
	title := widget.NewLabelWithStyle("QNibbler "+version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	sub := widget.NewLabel("Nibble-IT PostgreSQL Database Browser")
	head := container.NewHBox(icon, container.NewVBox(layout.NewSpacer(), title, sub, layout.NewSpacer()))

	// the animation: scaled up with sharp pixels
	const scale = 4
	ink := themeColor(theme.ColorNameForeground)
	scene := canvas.NewImageFromImage(nibbler.Frame(0, ink))
	scene.ScaleMode = canvas.ImageScalePixels
	scene.FillMode = canvas.ImageFillContain
	scene.SetMinSize(fyne.NewSize(nibbler.Width*scale, nibbler.Height*scale))
	anim := fyne.NewAnimation(time.Duration(nibbler.Loop*float64(time.Second)), func(f float32) {
		scene.Image = nibbler.Frame(float64(f)*nibbler.Loop, ink)
		scene.Refresh()
	})
	anim.Curve = fyne.AnimationLinear
	anim.RepeatCount = fyne.AnimationRepeatForever
	caption := widget.NewLabelWithStyle("8 bits = 1 byte  ·  4 bits = 1 nibble", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	love := widget.NewLabelWithStyle("Code with love by Robert de Laat – www.nibble-it.nl", fyne.TextAlignCenter, fyne.TextStyle{})
	// the paths: readable, but smaller than the rest (caption size, text colour)
	info := container.NewVBox()
	small := fyne.CurrentApp().Settings().Theme().Size(theme.SizeNameCaptionText)
	for _, line := range []string{
		"Data folder: " + u.data.Dir,
		"(" + u.data.Why + ")",
		"Query library: " + orBuiltin(u.queryFile(), "none of your own yet (the built-in queries are in the Built-in branch)"),
		"Reports: " + u.reportsLine(),
		"Your settings: " + u.cfgPath,
	} {
		t := canvas.NewText(line, themeColor(theme.ColorNameForeground))
		t.TextSize = small
		info.Add(t)
	}

	var d dialog.Dialog
	closeBtn := widget.NewButton("Close", func() { d.Hide() })
	closeBtn.Importance = widget.HighImportance
	content := container.NewVBox(head, scene, caption, love, widget.NewSeparator(), container.NewPadded(info),
		container.NewHBox(layout.NewSpacer(), closeBtn))
	d = dialog.NewCustomWithoutButtons("About QNibbler", content, u.w)
	d.SetOnClosed(anim.Stop)
	d.Resize(fyne.NewSize(560, 0))
	d.Show()
	anim.Start()
}
