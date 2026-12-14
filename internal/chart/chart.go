// Package chart has the drawing math shared by the charts in the window and
// in the HTML report: the colour palette, "nice" axis scales, and a donut
// image. It needs no chart library.
package chart

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// Palette: Nibble-IT blue first, then colours that stay apart for most kinds
// of colour blindness and in light and dark themes.
var Palette = []color.NRGBA{
	{0x02, 0x6E, 0x9F, 0xFF}, // Nibble-IT blue
	{0xF2, 0x8E, 0x2B, 0xFF}, // orange
	{0x3B, 0xA3, 0x6B, 0xFF}, // green
	{0xD6, 0x4E, 0x5B, 0xFF}, // red
	{0x8E, 0x6B, 0xC8, 0xFF}, // purple
	{0x2C, 0xB5, 0xC0, 0xFF}, // teal
	{0xC9, 0xA2, 0x27, 0xFF}, // ochre
	{0xE0, 0x7B, 0xB5, 0xFF}, // pink
	{0x6F, 0x85, 0x9A, 0xFF}, // slate
	{0x9C, 0x6B, 0x4E, 0xFF}, // brown
}

// Color i of the palette (wraps around).
func Color(i int) color.NRGBA { return Palette[i%len(Palette)] }

// ColorNames are the names of the palette colours, in its order; a query
// stores the name of its chart colour ("green"), so the file stays readable and
// right if the palette is ever reordered.
var ColorNames = []string{"blue", "orange", "green", "red", "purple", "teal", "ochre", "pink", "slate", "brown"}

// ColorIndex gives the palette index of a colour name (0, blue, when unknown or empty).
func ColorIndex(name string) int {
	name = strings.ToLower(strings.TrimSpace(name))
	for i, n := range ColorNames {
		if n == name {
			return i
		}
	}
	return 0
}

// ColorByName gives the palette colour of a name (blue when unknown or empty).
func ColorByName(name string) color.NRGBA { return Palette[ColorIndex(name)] }

// Hex gives "#rrggbb".
func Hex(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// Scale is an axis from Min to Max in steps of Step.
type Scale struct{ Min, Max, Step float64 }

// Ticks lists the tick values.
func (s Scale) Ticks() []float64 {
	var t []float64
	if s.Step <= 0 {
		return []float64{s.Min, s.Max}
	}
	for v := s.Min; v <= s.Max+s.Step/1e6; v += s.Step {
		t = append(t, roundTo(v, s.Step))
	}
	return t
}

// Pos gives the fraction 0..1 of v on the axis.
func (s Scale) Pos(v float64) float64 {
	if s.Max == s.Min {
		return 0
	}
	return (v - s.Min) / (s.Max - s.Min)
}

// IsPercent reports whether a column name says its values are percentages
// ("cache_hit_pct", "pct_used", "dead %", "percent_free").
func IsPercent(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "pct") || strings.Contains(n, "percent") || strings.Contains(n, "%")
}

// ValueScale is NiceScale for the values of a column: a percentage column
// whose values are all between 0 and 100 gets an axis up to 100, so 0.5% looks
// small and 98% looks nearly full.
func ValueScale(name string, values []float64, ticks int) Scale {
	if IsPercent(name) {
		in := true
		for _, v := range values {
			if v < 0 || v > 100 {
				in = false
				break
			}
		}
		if in {
			values = append(append([]float64(nil), values...), 100)
		}
	}
	return NiceScale(values, ticks)
}

// NiceScale makes an axis that includes 0 and all values, with about `ticks`
// round steps (1, 2, 2.5 or 5 times a power of ten).
func NiceScale(values []float64, ticks int) Scale {
	if ticks < 2 {
		ticks = 5
	}
	lo, hi := 0.0, 0.0
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	if lo == hi {
		hi = lo + 1
	}
	step := niceNum((hi-lo)/float64(ticks-1), true)
	return Scale{
		Min:  math.Floor(lo/step) * step,
		Max:  math.Ceil(hi/step) * step,
		Step: step,
	}
}

func niceNum(x float64, round bool) float64 {
	if x <= 0 {
		return 1
	}
	exp := math.Floor(math.Log10(x))
	f := x / math.Pow(10, exp)
	var nf float64
	switch {
	case round && f < 1.5:
		nf = 1
	case round && f < 2.25:
		nf = 2
	case round && f < 3:
		nf = 2.5
	case round && f < 7:
		nf = 5
	case round:
		nf = 10
	case f <= 1:
		nf = 1
	case f <= 2:
		nf = 2
	case f <= 5:
		nf = 5
	default:
		nf = 10
	}
	return nf * math.Pow(10, exp)
}

func roundTo(v, step float64) float64 {
	d := math.Max(0, -math.Floor(math.Log10(step))+1)
	p := math.Pow(10, d)
	return math.Round(v*p) / p
}

// FormatValue prints a number short: 1234567 -> "1.23M", 0.5 -> "0.5".
func FormatValue(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e12:
		return trimZeros(fmt.Sprintf("%.2f", v/1e12)) + "T"
	case a >= 1e9:
		return trimZeros(fmt.Sprintf("%.2f", v/1e9)) + "G"
	case a >= 1e6:
		return trimZeros(fmt.Sprintf("%.2f", v/1e6)) + "M"
	case a >= 1e4:
		return trimZeros(fmt.Sprintf("%.1f", v/1e3)) + "k"
	case a == math.Trunc(a):
		return strconv.FormatFloat(v, 'f', 0, 64)
	case a < 1:
		return trimZeros(fmt.Sprintf("%.4f", v)) // 0.025, not 0.03
	default:
		return trimZeros(fmt.Sprintf("%.2f", v))
	}
}

func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// Slice of a pie: a share of the total.
type Slice struct {
	Label string
	Value float64
	Share float64 // 0..1
	Color color.NRGBA
}

// Slices keeps the positive values, largest first; beyond maxSlices the rest
// is combined into "Other".
func Slices(labels []string, values []float64, maxSlices int) []Slice {
	type lv struct {
		l string
		v float64
	}
	var items []lv
	total := 0.0
	for i, v := range values {
		if v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) && i < len(labels) {
			items = append(items, lv{labels[i], v})
			total += v
		}
	}
	if total == 0 {
		return nil
	}
	// largest first (stable insertion sort; the lists are short)
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].v > items[j-1].v; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	if maxSlices > 1 && len(items) > maxSlices {
		other := 0.0
		for _, it := range items[maxSlices-1:] {
			other += it.v
		}
		items = append(items[:maxSlices-1], lv{"Other", other})
	}
	out := make([]Slice, len(items))
	for i, it := range items {
		out[i] = Slice{Label: it.l, Value: it.v, Share: it.v / total, Color: Color(i)}
	}
	return out
}

// Donut draws the slices as a ring (hole = fraction of the radius, 0 for a
// full pie) on a transparent square image of size pixels, antialiased.
func Donut(slices []Slice, size int, hole float64) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if len(slices) == 0 || size <= 0 {
		return img
	}
	// cumulative angles, starting at 12 o'clock, clockwise
	ends := make([]float64, len(slices))
	acc := 0.0
	for i, s := range slices {
		acc += s.Share
		ends[i] = acc
	}
	c := float64(size) / 2
	rOut := c - 1
	rIn := rOut * hole
	const ss = 4 // 4x4 samples per pixel
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := float64(x) + (float64(sx)+0.5)/ss - c
					py := float64(y) + (float64(sy)+0.5)/ss - c
					d := math.Hypot(px, py)
					if d > rOut || d < rIn {
						continue
					}
					ang := math.Atan2(px, -py) / (2 * math.Pi) // 0 at top, clockwise
					if ang < 0 {
						ang++
					}
					k := 0
					for k < len(ends)-1 && ang > ends[k] {
						k++
					}
					col := slices[k].Color
					r += float64(col.R)
					g += float64(col.G)
					b += float64(col.B)
					a++
				}
			}
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(r / a), G: uint8(g / a), B: uint8(b / a),
					A: uint8(255 * a / (ss * ss)),
				})
			}
		}
	}
	return img
}
