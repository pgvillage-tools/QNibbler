package resultset

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func sp(s string) *string { return &s }

func sample() *Result {
	r := &Result{Columns: []string{"name", "value"}}
	r.AddRow([]*string{sp("a"), sp("10")})
	r.AddRow([]*string{sp("b, \"c\""), nil})
	r.AddRow([]*string{nil, sp("2.5")})
	r.AddRow([]*string{sp("d"), sp("x")})
	return r
}

func TestCellsAndCSV(t *testing.T) {
	r := sample()
	if r.Cell(1, 1) != NullText || !r.IsNull(1, 1) || r.Cell(0, 1) != "10" || r.Cell(9, 9) != "" {
		t.Fatal("cell access wrong")
	}
	var b bytes.Buffer
	if err := r.WriteCSV(&b); err != nil {
		t.Fatal(err)
	}
	want := "name,value\na,10\n\"b, \"\"c\"\"\",\n,2.5\nd,x\n"
	if b.String() != want {
		t.Fatalf("csv:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestSeries(t *testing.T) {
	r := sample()
	labels, values, err := r.Series(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(labels, "|") != "a|(null)" || len(values) != 2 || values[1] != 2.5 {
		t.Fatalf("got %v %v", labels, values)
	}
	if _, _, err := r.Series(0, 5); err == nil {
		t.Fatal("expected error for missing column")
	}
	if _, _, err := r.Series(1, 0); err == nil {
		t.Fatal("expected error for non-numeric column")
	}
}

func TestSummaryAndFormat(t *testing.T) {
	r := sample()
	r.TotalRows = 1200
	r.Duration = 34 * time.Millisecond
	if got := r.Summary(); got != "Showing 4 of 1,200 rows (row limit) in 34 ms" {
		t.Fatalf("got %q", got)
	}
	if got := (&Result{Tag: "UPDATE 3", Duration: 2 * time.Second}).Summary(); got != "UPDATE 3 in 2.00 s" {
		t.Fatalf("got %q", got)
	}
	if Thousands(-1234567) != "-1,234,567" || Thousands(999) != "999" {
		t.Fatal("thousands")
	}
	if r.NumericColumn(1) { // has "x"
		t.Fatal("column 1 is not numeric")
	}
	if v, ok := ParseNumber(" 99.5% "); !ok || v != 99.5 {
		t.Fatal("ParseNumber")
	}
}

func TestSortBy(t *testing.T) {
	r := &Result{Columns: []string{"name", "n"}}
	for _, v := range [][2]*string{{sp("b"), sp("10")}, {sp("A"), sp("9")}, {nil, sp("100")}, {sp("c"), nil}} {
		r.AddRow([]*string{v[0], v[1]})
	}
	r.SortBy(1, false) // numeric: 9, 10, 100, NULL
	if r.Cell(0, 1) != "9" || r.Cell(2, 1) != "100" || !r.IsNull(3, 1) || r.Cell(3, 0) != "c" {
		t.Fatalf("numeric sort: %v", r.Rows)
	}
	r.SortBy(0, true) // text desc, NULL last: c, b, A, NULL
	if r.Cell(0, 0) != "c" || r.Cell(2, 0) != "A" || !r.IsNull(3, 0) || r.Cell(3, 1) != "100" {
		t.Fatalf("text sort: %v", r.Rows)
	}
}
