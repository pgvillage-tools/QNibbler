package resultset

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

func exportSample() *Result {
	r := &Result{
		Columns: []string{"id", "name", "ok", "size", "id", "big"},
		Kinds:   []Kind{KindNumber, KindText, KindBool, KindNumber, KindNumber, KindNumber},
	}
	s := func(v string) *string { return &v }
	r.AddRow([]*string{s("1"), s("a\tb\nc & <d> \"e\""), s("true"), s("1.5"), s("7"), s("1234567890123456789")})
	r.AddRow([]*string{s("2"), nil, s("false"), s("NaN"), nil, s("-3e5")})
	return r
}

func TestTSV(t *testing.T) {
	var b bytes.Buffer
	if err := exportSample().WriteTSV(&b); err != nil {
		t.Fatal(err)
	}
	want := "id\tname\tok\tsize\tid\tbig\n1\ta b c & <d> \"e\"\ttrue\t1.5\t7\t1234567890123456789\n2\t\tfalse\tNaN\t\t-3e5\n"
	if b.String() != want {
		t.Errorf("got %q", b.String())
	}
}

func TestJSON(t *testing.T) {
	var b bytes.Buffer
	if err := exportSample().WriteJSON(&b); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	d := json.NewDecoder(&b)
	d.UseNumber()
	if err := d.Decode(&rows); err != nil {
		t.Fatalf("%v\n%s", err, b.String())
	}
	r0, r1 := rows[0], rows[1]
	if r0["id"] != json.Number("1") || r0["id_2"] != json.Number("7") || r0["ok"] != true ||
		r0["name"] != "a\tb\nc & <d> \"e\"" || r0["big"] != json.Number("1234567890123456789") {
		t.Errorf("row 0: %v", r0)
	}
	if r1["name"] != nil || r1["ok"] != false || r1["size"] != "NaN" || r1["id_2"] != nil {
		t.Errorf("row 1: %v", r1)
	}
	var e bytes.Buffer
	(&Result{Columns: []string{"x"}}).WriteJSON(&e)
	if strings.TrimSpace(e.String()) != "[]" {
		t.Errorf("empty: %q", e.String())
	}
}

func TestXLSX(t *testing.T) {
	var b bytes.Buffer
	skipped, err := exportSample().WriteXLSX(&b, "Active: queries [1]")
	if err != nil || skipped != 0 {
		t.Fatal(err, skipped)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var sheet string
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
		if f.Name == "xl/worksheets/sheet1.xml" {
			sheet = string(data)
		}
		if f.Name == "xl/workbook.xml" && !strings.Contains(string(data), `name="Active queries 1"`) {
			t.Errorf("sheet name: %s", data)
		}
	}
	for _, s := range []string{`<c r="A2"><v>1</v></c>`, `<c r="C2" t="b"><v>1</v></c>`, `<c r="D2"><v>1.5</v></c>`,
		`>1234567890123456789<`, `<c r="D3" t="inlineStr"><is><t xml:space="preserve">NaN</t>`, `<c r="F3"><v>-3e5</v></c>`,
		`&amp; &lt;d&gt;`} {
		if !strings.Contains(sheet, s) {
			t.Errorf("missing %s in\n%s", s, sheet)
		}
	}
	if strings.Contains(sheet, `r="B3"`) {
		t.Error("NULL must be an empty cell")
	}
	if p := os.Getenv("XLSX_OUT"); p != "" {
		os.WriteFile(p, b.Bytes(), 0644)
	}
}

func TestColName(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"} {
		if got := colName(i); got != want {
			t.Errorf("colName(%d) = %s, want %s", i, got, want)
		}
	}
}

func TestSubsetAndRowCSV(t *testing.T) {
	r := exportSample()
	s := r.Subset(func(i int) bool { return i == 1 })
	if len(s.Rows) != 1 || s.TotalRows != 1 || s.Truncated() || s.Cell(0, 0) != "2" || !s.IsNull(0, 1) || s.KindOf(2) != KindBool {
		t.Errorf("subset: %+v", s)
	}
	var b bytes.Buffer
	if err := r.RowCSV(&b, 1); err != nil || b.String() != "2,,false,NaN,,-3e5\n" {
		t.Errorf("row csv %q %v", b.String(), err)
	}
}
