package nibbler

import (
	"image"
	"math"
)

// The status bar Nibbler: a small version of the critter that shows what
// QNibbler is doing. Mascot draws him for a mood, t seconds after the mood
// started; the GUI goes back to Idle when a short mood is over.

// Mood of the status bar Nibbler.
type Mood int

const (
	Idle  Mood = iota // standing, blinks now and then
	Busy              // chomping while a statement runs
	Hop               // a happy hop: a result arrived
	Shock             // big eyes: something failed
	Jump              // a big jump: Stop was pressed
)

// Duration of a short mood in seconds (0: lasts until changed).
func (m Mood) Duration() float64 {
	switch m {
	case Hop:
		return 0.6
	case Jump:
		return 0.8
	case Shock:
		return 1.6
	}
	return 0
}

// Size of the mascot picture in pixels (room above him for hops).
const (
	MascotWidth  = 14
	MascotHeight = 17
)

var blinkFace = []string{
	"...OOOOOO...",
	"..OOOOOOOO..",
	".OOOOOOOOOO.",
	".OOOOOOOOOO.",
	".OKKOOOOKKO.",
	".OOOOOOOOOO.",
	".OOKKKKKKOO.",
	".OOOOOOOOOO.",
	".oOOOOOOOOo.",
	"..oooooooo..",
}

var shockFace = []string{
	"...OOOOOO...",
	"..OOOOOOOO..",
	".WWWOOOOWWW.",
	".WKWOOOOWKW.",
	".WWWOOOOWWW.",
	".OOOOOOOOOO.",
	".OOOKKKKOOO.",
	".OOOKRRKOOO.",
	".oOOKKKKOOo.",
	"..oooooooo..",
}

// Mascot draws the status bar Nibbler.
func Mascot(m Mood, t float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, MascotWidth, MascotHeight))
	face, step, dx, dy := closedFace, 0, 1, 0.0
	switch m {
	case Idle:
		if math.Mod(t, 4) > 3.82 {
			face = blinkFace
		}
	case Busy:
		if int(t/0.15)%2 == 0 {
			face = openFace
		}
		step = int(t/0.3) % 2
		dy = -math.Abs(math.Sin(t*math.Pi/0.3)) * 1
	case Hop:
		dy = -math.Sin(math.Min(t/Hop.Duration(), 1)*math.Pi) * 3
		step = 1
	case Jump:
		dy = -math.Sin(math.Min(t/Jump.Duration(), 1)*math.Pi) * 5
		face = openFace
		step = 1
	case Shock:
		face = shockFace
		if t < 0.5 {
			dx = 1 + int(t/0.06)%2*2 - 1 // shakes left and right
		}
	}
	y := MascotHeight - len(face) - 2 + int(math.Round(dy))
	drawSprite(img, face, dx, y, pal)
	drawSprite(img, feet[step], dx, y+len(face), pal)
	return img
}
