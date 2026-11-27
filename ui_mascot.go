package main

import (
	"bytes"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"QNibbler/internal/nibbler"
)

// The status bar Nibbler shows what QNibbler is doing: he chomps while a
// statement runs, hops when a result arrives, looks shocked at an error and
// jumps when Stop is pressed. He replaces the grey progress bar.

type mascot struct {
	img   *canvas.Image
	mood  nibbler.Mood
	since time.Time
	last  []byte // pixels of the frame on screen: only redraw on a change
}

const mascotScale = 2

func newMascot() *mascot {
	m := &mascot{since: time.Now()}
	m.img = canvas.NewImageFromImage(nibbler.Mascot(nibbler.Idle, 0))
	m.img.ScaleMode = canvas.ImageScalePixels
	m.img.FillMode = canvas.ImageFillContain
	m.img.SetMinSize(fyne.NewSize(nibbler.MascotWidth*mascotScale, nibbler.MascotHeight*mascotScale))
	anim := fyne.NewAnimation(time.Second, func(float32) { m.tick() })
	anim.RepeatCount = fyne.AnimationRepeatForever
	anim.Start()
	return m
}

// set changes the mood. A short mood (hop, shock, jump) does not replace
// Busy: a new statement keeps him chomping.
func (m *mascot) set(mood nibbler.Mood) {
	if m == nil {
		return
	}
	if m.mood == nibbler.Busy && mood.Duration() > 0 && mood != nibbler.Jump {
		return
	}
	m.mood, m.since = mood, time.Now()
	m.tick()
}

func (m *mascot) tick() {
	t := time.Since(m.since).Seconds()
	if d := m.mood.Duration(); d > 0 && t > d {
		m.mood, m.since, t = nibbler.Idle, time.Now(), 0
	}
	frame := nibbler.Mascot(m.mood, t)
	if bytes.Equal(frame.Pix, m.last) {
		return
	}
	m.last = frame.Pix
	m.img.Image = frame
	m.img.Refresh()
}
