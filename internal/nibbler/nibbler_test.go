package nibbler

import (
	"image/color"
	"testing"
)

func TestFrames(t *testing.T) {
	ink := color.Black
	for f := 0; f <= int(Loop*30); f++ {
		img := Frame(float64(f)/30, ink)
		if b := img.Bounds(); b.Dx() != Width || b.Dy() != Height {
			t.Fatalf("frame %d: size %v", f, b)
		}
	}
	// at the start the whole byte is there; after the meal four bits are gone
	if s := at(0); s.eaten != 0 {
		t.Errorf("start: %d bits eaten", s.eaten)
	}
	if s := at(eatEnd + 0.1); s.eaten != 4 || s.heart < 0 {
		t.Errorf("after eating: %+v", s)
	}
	if s := at(Loop - 0.01); s.fade < 0.99 {
		t.Errorf("end of loop: bits not back (%v)", s.fade)
	}
}

func TestMascot(t *testing.T) {
	for _, m := range []Mood{Idle, Busy, Hop, Shock, Jump} {
		for k := 0; k < 60; k++ {
			img := Mascot(m, float64(k)/30)
			if b := img.Bounds(); b.Dx() != MascotWidth || b.Dy() != MascotHeight {
				t.Fatalf("mood %d: size %v", m, b)
			}
		}
	}
	if Idle.Duration() != 0 || Busy.Duration() != 0 || Shock.Duration() <= 0 {
		t.Error("durations")
	}
}
