package resultset

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// exportSample has a duplicate column name, NULLs, a text with tab, new line
// and XML characters, NaN, and a number too large for a float.
func exportSample() *Result {
	r := &Result{
		Columns: []string{"id", "name", "ok", "size", "id", "big"},
		Kinds:   []Kind{KindNumber, KindText, KindBool, KindNumber, KindNumber, KindNumber},
	}
	r.AddRow([]*string{sp("1"), sp("a\tb\nc & <d> \"e\""), sp("true"), sp("1.5"), sp("7"), sp("1234567890123456789")})
	r.AddRow([]*string{sp("2"), nil, sp("false"), sp("NaN"), nil, sp("-3e5")})
	return r
}

var _ = Describe("Export as TSV", func() {
	It("writes a header and the rows, with tabs and new lines in values as spaces", func() {
		var b bytes.Buffer
		Expect(exportSample().WriteTSV(&b)).To(Succeed())
		Expect(b.String()).To(Equal("id\tname\tok\tsize\tid\tbig\n1\ta b c & <d> \"e\"\ttrue\t1.5\t7\t1234567890123456789\n2\t\tfalse\tNaN\t\t-3e5\n"))
	})
})

var _ = Describe("Export as JSON", func() {
	var rows []map[string]any
	BeforeEach(func() {
		var b bytes.Buffer
		Expect(exportSample().WriteJSON(&b)).To(Succeed())
		d := json.NewDecoder(&b)
		d.UseNumber()
		Expect(d.Decode(&rows)).To(Succeed())
	})

	It("writes numbers as numbers, also those too large for a float", func() {
		Expect(rows[0]["id"]).To(Equal(json.Number("1")))
		Expect(rows[0]["big"]).To(Equal(json.Number("1234567890123456789")))
	})

	It("gives a duplicate column name a number", func() {
		Expect(rows[0]["id_2"]).To(Equal(json.Number("7")))
	})

	It("writes booleans as booleans and text as it is", func() {
		Expect(rows[0]["ok"]).To(Equal(true))
		Expect(rows[1]["ok"]).To(Equal(false))
		Expect(rows[0]["name"]).To(Equal("a\tb\nc & <d> \"e\""))
	})

	It("writes NULL as null and NaN as text", func() {
		Expect(rows[1]["name"]).To(BeNil())
		Expect(rows[1]["id_2"]).To(BeNil())
		Expect(rows[1]["size"]).To(Equal("NaN"))
	})

	It("writes an empty list for a result without rows", func() {
		var e bytes.Buffer
		Expect((&Result{Columns: []string{"x"}}).WriteJSON(&e)).To(Succeed())
		Expect(e.String()).To(MatchRegexp(`^\[\]\s*$`))
	})
})

var _ = Describe("Export as Excel", func() {
	var sheet, workbook string
	BeforeEach(func() {
		var b bytes.Buffer
		skipped, err := exportSample().WriteXLSX(&b, "Active: queries [1]")
		Expect(err).NotTo(HaveOccurred())
		Expect(skipped).To(BeZero())
		zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		Expect(err).NotTo(HaveOccurred())
		for _, f := range zr.File {
			rc, err := f.Open()
			Expect(err).NotTo(HaveOccurred())
			data, _ := io.ReadAll(rc)
			rc.Close()
			// every part is well-formed XML
			dec := xml.NewDecoder(bytes.NewReader(data))
			for {
				_, err := dec.Token()
				if err == io.EOF {
					break
				}
				Expect(err).NotTo(HaveOccurred(), f.Name)
			}
			switch f.Name {
			case "xl/worksheets/sheet1.xml":
				sheet = string(data)
			case "xl/workbook.xml":
				workbook = string(data)
			}
		}
		if p := os.Getenv("XLSX_OUT"); p != "" {
			Expect(os.WriteFile(p, b.Bytes(), 0o644)).To(Succeed())
		}
	})

	It("names the sheet without the characters Excel does not allow", func() {
		Expect(workbook).To(ContainSubstring(`name="Active queries 1"`))
	})

	It("writes numbers, booleans and escaped text in their cells", func() {
		for _, want := range []string{`<c r="A2"><v>1</v></c>`, `<c r="C2" t="b"><v>1</v></c>`, `<c r="D2"><v>1.5</v></c>`,
			`>1234567890123456789<`, `<c r="D3" t="inlineStr"><is><t xml:space="preserve">NaN</t>`, `<c r="F3"><v>-3e5</v></c>`,
			`&amp; &lt;d&gt;`} {
			Expect(sheet).To(ContainSubstring(want))
		}
	})

	It("leaves a NULL cell empty", func() {
		Expect(sheet).NotTo(ContainSubstring(`r="B3"`))
	})
})

var _ = DescribeTable("Excel column names",
	func(i int, want string) { Expect(colName(i)).To(Equal(want)) },
	Entry(nil, 0, "A"),
	Entry(nil, 25, "Z"),
	Entry(nil, 26, "AA"),
	Entry(nil, 51, "AZ"),
	Entry(nil, 52, "BA"),
	Entry(nil, 701, "ZZ"),
	Entry(nil, 702, "AAA"),
)

var _ = Describe("Subset and RowCSV", func() {
	It("keeps the chosen rows with their kinds", func() {
		s := exportSample().Subset(func(i int) bool { return i == 1 })
		Expect(s.Rows).To(HaveLen(1))
		Expect(s.TotalRows).To(Equal(1))
		Expect(s.Truncated()).To(BeFalse())
		Expect(s.Cell(0, 0)).To(Equal("2"))
		Expect(s.IsNull(0, 1)).To(BeTrue())
		Expect(s.KindOf(2)).To(Equal(KindBool))
	})

	It("writes one row as CSV", func() {
		var b bytes.Buffer
		Expect(exportSample().RowCSV(&b, 1)).To(Succeed())
		Expect(b.String()).To(Equal("2,,false,NaN,,-3e5\n"))
	})
})
