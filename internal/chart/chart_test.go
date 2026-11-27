package chart

import (
	"math"
	"testing"
)

func TestNiceScale(t *testing.T) {
	s := NiceScale([]float64{3, 97.4}, 5)
	if s.Min != 0 || s.Max != 100 || s.Step != 25 {
		t.Fatalf("got %+v", s)
	}
	s = NiceScale([]float64{-12, 40}, 5)
	if s.Min > -12 || s.Max < 40 || s.Pos(0) <= 0 {
		t.Fatalf("negative: %+v", s)
	}
	if got := NiceScale(nil, 5); got.Max != 1 {
		t.Fatalf("empty: %+v", got)
	}
	ticks := NiceScale([]float64{0.3}, 4).Ticks()
	if len(ticks) < 2 || ticks[len(ticks)-1] < 0.3 {
		t.Fatalf("ticks %v", ticks)
	}
}

func TestFormatValue(t *testing.T) {
	cases := map[float64]string{0: "0", 12: "12", 0.5: "0.5", 12500: "12.5k", 1234567: "1.23M", 3e9: "3G", 99.25: "99.25", 0.025: "0.025", 0.075: "0.075"}
	for v, want := range cases {
		if got := FormatValue(v); got != want {
			t.Errorf("FormatValue(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestSlicesAndDonut(t *testing.T) {
	labels := []string{"a", "b", "c", "d", "neg", "zero"}
	values := []float64{1, 5, 3, 1, -4, 0}
	sl := Slices(labels, values, 3)
	if len(sl) != 3 || sl[0].Label != "b" || sl[2].Label != "Other" || sl[2].Value != 2 {
		t.Fatalf("slices %+v", sl)
	}
	sum := 0.0
	for _, s := range sl {
		sum += s.Share
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Fatalf("shares sum to %v", sum)
	}
	img := Donut(sl, 64, 0.5)
	if _, _, _, a := img.At(32, 32).RGBA(); a != 0 {
		t.Fatal("hole should be transparent")
	}
	if _, _, _, a := img.At(32, 4).RGBA(); a == 0 {
		t.Fatal("ring should be painted")
	}
	if Slices(labels[:1], []float64{0}, 5) != nil {
		t.Fatal("all zero should give no slices")
	}
}
