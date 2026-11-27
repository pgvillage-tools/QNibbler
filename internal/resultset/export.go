package resultset

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is the kind of value a column holds, from its PostgreSQL type. The
// JSON and Excel exports use it to write numbers and booleans as such.
type Kind int

const (
	KindText   Kind = iota // everything else, written as text
	KindNumber             // smallint, integer, bigint, real, double, numeric, oid
	KindBool               // boolean
)

// KindOf gives the kind of column col (text when unknown).
func (r *Result) KindOf(col int) Kind {
	if r == nil || col < 0 || col >= len(r.Kinds) {
		return KindText
	}
	return r.Kinds[col]
}

// WriteTSV writes the result tab-separated with a header line, the format a
// spreadsheet (Excel, Numbers, LibreOffice) splits into columns on paste.
// NULL becomes an empty field; tabs and line breaks inside a value become spaces.
func (r *Result) WriteTSV(w io.Writer) error {
	bw := bufio.NewWriter(w)
	clean := strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ")
	line := func(cells []string) {
		for j, c := range cells {
			if j > 0 {
				bw.WriteByte('\t')
			}
			bw.WriteString(clean.Replace(c))
		}
		bw.WriteString("\n")
	}
	line(r.Columns)
	for i, row := range r.Rows {
		out := make([]string, len(row))
		for j := range row {
			if !r.IsNull(i, j) {
				out[j] = row[j]
			}
		}
		line(out)
	}
	return bw.Flush()
}

// uniqueNames: column names usable as JSON keys; a repeated name gets _2, _3, ...
func uniqueNames(cols []string) []string {
	seen := map[string]bool{}
	out := make([]string, len(cols))
	for i, c := range cols {
		name := c
		for n := 2; seen[name]; n++ {
			name = c + "_" + strconv.Itoa(n)
		}
		seen[name] = true
		out[i] = name
	}
	return out
}

// jsonNumber: the text is a number JSON accepts as it is (not NaN, Infinity, 1.e5, ...).
func jsonNumber(s string) bool {
	return s != "" && json.Valid([]byte(s)) && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r == '-' || r == '+' || r == '.' || r == 'e' || r == 'E')
	}) < 0
}

// WriteJSON writes the result as a JSON array with one object per row, keys in
// column order. Numbers and booleans are written as such, NULL as null, the
// rest (dates, arrays, json columns, ...) as the text PostgreSQL gives.
func (r *Result) WriteJSON(w io.Writer) error {
	bw := bufio.NewWriter(w)
	keys := uniqueNames(r.Columns)
	quoted := make([][]byte, len(keys))
	for j, k := range keys {
		quoted[j], _ = json.Marshal(k)
	}
	if len(r.Rows) == 0 {
		bw.WriteString("[]\n")
		return bw.Flush()
	}
	bw.WriteString("[\n")
	for i, row := range r.Rows {
		bw.WriteString("  {")
		for j := range r.Columns {
			if j > 0 {
				bw.WriteString(", ")
			}
			bw.Write(quoted[j])
			bw.WriteString(": ")
			var v string
			if j < len(row) {
				v = row[j]
			}
			switch {
			case r.IsNull(i, j) || j >= len(row):
				bw.WriteString("null")
			case r.KindOf(j) == KindNumber && jsonNumber(v):
				bw.WriteString(v)
			case r.KindOf(j) == KindBool && (v == "true" || v == "false"):
				bw.WriteString(v)
			default:
				b, _ := json.Marshal(v)
				bw.Write(b)
			}
		}
		bw.WriteString("}")
		if i < len(r.Rows)-1 {
			bw.WriteString(",")
		}
		bw.WriteString("\n")
	}
	bw.WriteString("]\n")
	return bw.Flush()
}

// Excel limits.
const (
	xlsxMaxRows    = 1048576
	xlsxMaxCellLen = 32767
)

// xmlText escapes text for XML and drops characters XML cannot hold.
func xmlText(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case c == '>':
			b.WriteString("&gt;")
		case c == '"':
			b.WriteString("&quot;")
		case c == '\t' || c == '\n' || c == '\r':
			b.WriteRune(c)
		case c < 0x20 || c == 0xFFFE || c == 0xFFFF || c == utf8.RuneError:
			// not allowed in XML
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// colName: 0 → A, 25 → Z, 26 → AA.
func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// excelNumber: a number Excel can hold exactly. Longer integers (bigint ids)
// and special values (NaN, Infinity) stay text so nothing is rounded.
func excelNumber(s string) bool {
	if !jsonNumber(s) {
		return false
	}
	digits := 0
	for _, c := range s {
		if c == 'e' || c == 'E' {
			break
		}
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	return digits <= 15
}

// WriteXLSX writes the result as an Excel workbook (.xlsx) with one sheet:
// a bold, frozen header row with a filter, numbers as numbers, booleans as
// TRUE/FALSE, NULL as an empty cell and everything else as text. It returns
// the number of rows that did not fit (Excel's row limit); normally 0.
func (r *Result) WriteXLSX(w io.Writer, sheetName string) (skipped int, err error) {
	zw := zip.NewWriter(w)
	add := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, content)
		return err
	}
	sheetName = excelSheetName(sheetName)
	const hdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	files := []struct{ name, body string }{
		{"[Content_Types].xml", hdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`</Types>`},
		{"_rels/.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`},
		{"xl/workbook.xml", hdr + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="` + xmlText(sheetName) + `" sheetId="1" r:id="rId1"/></sheets>` +
			`<definedNames><definedName name="_xlnm._FilterDatabase" localSheetId="0" hidden="1">'` +
			xmlText(strings.ReplaceAll(sheetName, "'", "''")) + `'!$A$1:$` + colName(max(len(r.Columns), 1)-1) + `$1</definedName></definedNames>` +
			`</workbook>`},
		{"xl/_rels/workbook.xml.rels", hdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`},
		{"xl/styles.xml", hdr + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
			`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>` +
			`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
			`</styleSheet>`},
	}
	for _, f := range files {
		if err := add(f.name, f.body); err != nil {
			return 0, err
		}
	}

	f, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return 0, err
	}
	bw := bufio.NewWriter(f)
	bw.WriteString(hdr + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	bw.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	if len(r.Columns) > 0 {
		bw.WriteString(`<cols>`)
		for j := range r.Columns {
			bw.WriteString(fmt.Sprintf(`<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, j+1, j+1, r.columnWidth(j)))
		}
		bw.WriteString(`</cols>`)
	}
	bw.WriteString(`<sheetData>`)
	text := func(ref, s string, style string) {
		if utf8.RuneCountInString(s) > xlsxMaxCellLen {
			s = string([]rune(s)[:xlsxMaxCellLen])
		}
		bw.WriteString(`<c r="` + ref + `" t="inlineStr"` + style + `><is><t xml:space="preserve">` + xmlText(s) + `</t></is></c>`)
	}
	bw.WriteString(`<row r="1">`)
	for j, c := range r.Columns {
		text(colName(j)+"1", c, ` s="1"`)
	}
	bw.WriteString(`</row>`)
	rows := r.Rows
	if len(rows) > xlsxMaxRows-1 {
		skipped = len(rows) - (xlsxMaxRows - 1)
		rows = rows[:xlsxMaxRows-1]
	}
	for i, row := range rows {
		n := strconv.Itoa(i + 2)
		bw.WriteString(`<row r="` + n + `">`)
		for j, v := range row {
			if r.IsNull(i, j) {
				continue
			}
			ref := colName(j) + n
			switch {
			case r.KindOf(j) == KindNumber && excelNumber(v):
				bw.WriteString(`<c r="` + ref + `"><v>` + v + `</v></c>`)
			case r.KindOf(j) == KindBool && (v == "true" || v == "false"):
				b := "0"
				if v == "true" {
					b = "1"
				}
				bw.WriteString(`<c r="` + ref + `" t="b"><v>` + b + `</v></c>`)
			default:
				text(ref, v, "")
			}
		}
		bw.WriteString(`</row>`)
	}
	bw.WriteString(`</sheetData>`)
	if len(r.Columns) > 0 {
		bw.WriteString(`<autoFilter ref="A1:` + colName(len(r.Columns)-1) + `1"/>`)
	}
	bw.WriteString(`</worksheet>`)
	if err := bw.Flush(); err != nil {
		return 0, err
	}
	return skipped, zw.Close()
}

// columnWidth: a width in characters for column j, from the header and the
// first rows, between 6 and 60.
func (r *Result) columnWidth(j int) float64 {
	w := utf8.RuneCountInString(r.Columns[j]) + 3 // room for the filter button
	for i := 0; i < len(r.Rows) && i < 200; i++ {
		if j < len(r.Rows[i]) {
			if n := utf8.RuneCountInString(r.Rows[i][j]); n > w {
				w = n
			}
		}
	}
	return float64(min(max(w+1, 6), 60))
}

// excelSheetName: at most 31 characters, none of : \ / ? * [ ], not empty.
func excelSheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:\/?*[]`, r) || r < 0x20 {
			return ' '
		}
		return r
	}, s)
	s = strings.Trim(strings.Join(strings.Fields(s), " "), "'")
	if r := []rune(s); len(r) > 31 {
		s = strings.TrimSpace(string(r[:31]))
	}
	if s == "" {
		s = "Result"
	}
	return s
}
