package chart

import (
	"fmt"
	"strings"
	"testing"
)

func TestBuildHeatOrderAndGaps(t *testing.T) {
	// days in the query's order, hours as numbers (out of order in the result)
	rows := []string{"Mon", "Mon", "Tue", "Wed", "Tue"}
	cols := []string{"10", "9", "9", "14", "10"}
	vals := []float64{5, 3, 7, 1, 2}
	h, err := BuildHeat(rows, cols, vals)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(h.Rows, ",") != "Mon,Tue,Wed" {
		t.Errorf("rows keep their order: %v", h.Rows)
	}
	if strings.Join(h.Cols, ",") != "9,10,14" {
		t.Errorf("numeric columns are sorted as numbers: %v", h.Cols)
	}
	if v, ok := h.Value(0, 1); !ok || v != 5 {
		t.Errorf("Mon 10: %v %v", v, ok)
	}
	if _, ok := h.Value(2, 0); ok {
		t.Error("Wed 9 has no value: empty, not 0")
	}
	if h.Min != 1 || h.Max != 7 || h.Filled != 5 || h.Summed {
		t.Errorf("min %v max %v filled %d summed %v", h.Min, h.Max, h.Filled, h.Summed)
	}
	if h.Share(7) != 1 || h.Share(1) != 0 || h.Share(4) != 0.5 {
		t.Error("share")
	}
}

func TestBuildHeatSumsDuplicates(t *testing.T) {
	h, err := BuildHeat([]string{"a", "a"}, []string{"x", "x"}, []float64{2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := h.Value(0, 0); v != 5 || !h.Summed {
		t.Errorf("a pair that comes twice is added up: %v %v", v, h.Summed)
	}
	if h.Share(5) != 1 {
		t.Error("all values equal: full colour")
	}
}

func TestBuildHeatLimits(t *testing.T) {
	var rows, cols []string
	var vals []float64
	for i := 0; i <= MaxHeatCols; i++ {
		rows = append(rows, "r")
		cols = append(cols, fmt.Sprintf("c%d", i))
		vals = append(vals, 1)
	}
	if _, err := BuildHeat(rows, cols, vals); err == nil || !strings.Contains(err.Error(), "at most 50") {
		t.Errorf("too many columns: %v", err)
	}
	if _, err := BuildHeat(cols, rows, vals); err != nil {
		t.Errorf("51 rows is fine: %v", err)
	}
	if _, err := BuildHeat(nil, nil, nil); err == nil {
		t.Error("no rows")
	}
}

func TestHeatColor(t *testing.T) {
	lo, hi := HeatColor(Color(0), 0), HeatColor(Color(0), 1)
	if lo.A >= hi.A || hi.A != 255 || lo.R != hi.R {
		t.Errorf("one colour, light to full: %v %v", lo, hi)
	}
	if HeatDark(0.2) || !HeatDark(0.9) {
		t.Error("text colour switch")
	}
}

func TestColorNames(t *testing.T) {
	if len(ColorNames) != len(Palette) {
		t.Fatalf("%d names for %d colours", len(ColorNames), len(Palette))
	}
	if ColorByName("green") != Palette[2] || ColorByName(" Green ") != Palette[2] {
		t.Error("green")
	}
	if ColorByName("") != Palette[0] || ColorByName("mauve") != Palette[0] || ColorIndex("brown") != 9 {
		t.Error("unknown or empty is blue")
	}
}
