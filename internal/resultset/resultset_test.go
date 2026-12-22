package resultset

import (
	"bytes"
	"math"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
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

var _ = Describe("Cells", func() {
	It("shows NULL as NULL, and nothing outside the result", func() {
		r := sample()
		Expect(r.Cell(1, 1)).To(Equal(NullText))
		Expect(r.IsNull(1, 1)).To(BeTrue())
		Expect(r.Cell(0, 1)).To(Equal("10"))
		Expect(r.Cell(9, 9)).To(BeEmpty())
	})

	It("writes CSV with quotes where needed", func() {
		var b bytes.Buffer
		Expect(sample().WriteCSV(&b)).To(Succeed())
		Expect(b.String()).To(Equal("name,value\na,10\n\"b, \"\"c\"\"\",\n,2.5\nd,x\n"))
	})
})

var _ = Describe("Series for a chart", func() {
	It("takes the rows with a number, NULL labels as (null)", func() {
		labels, values, err := sample().Series(0, 1)
		Expect(err).NotTo(HaveOccurred())
		Expect(labels).To(Equal([]string{"a", "(null)"}))
		Expect(values).To(Equal([]float64{10, 2.5}))
	})

	It("refuses a column that is not there", func() {
		_, _, err := sample().Series(0, 5)
		Expect(err).To(HaveOccurred())
	})

	It("refuses a column without numbers", func() {
		_, _, err := sample().Series(1, 0)
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("Summary and number formats", func() {
	It("says how many rows were shown of how many, and how long it took", func() {
		r := sample()
		r.TotalRows = 1200
		r.Duration = 34 * time.Millisecond
		Expect(r.Summary()).To(Equal("Showing 4 of 1,200 rows (row limit) in 34 ms"))
	})

	It("gives the command tag for a statement without rows", func() {
		Expect((&Result{Tag: "UPDATE 3", Duration: 2 * time.Second}).Summary()).To(Equal("UPDATE 3 in 2.00 s"))
	})

	It("writes thousands with commas", func() {
		Expect(Thousands(-1234567)).To(Equal("-1,234,567"))
		Expect(Thousands(999)).To(Equal("999"))
	})

	It("sees a column with text in it as not numeric", func() {
		Expect(sample().NumericColumn(1)).To(BeFalse())
	})

	It("reads a number with spaces and a percent sign", func() {
		v, ok := ParseNumber(" 99.5% ")
		Expect(ok).To(BeTrue())
		Expect(v).To(BeNumerically("==", 99.5))
	})
})

var _ = Describe("Sorting", func() {
	var r *Result
	BeforeEach(func() {
		r = &Result{Columns: []string{"name", "n"}}
		for _, v := range [][2]*string{{sp("b"), sp("10")}, {sp("A"), sp("9")}, {nil, sp("100")}, {sp("c"), nil}} {
			r.AddRow([]*string{v[0], v[1]})
		}
	})

	It("sorts numbers as numbers, NULL last", func() {
		r.SortBy(1, false) // 9, 10, 100, NULL
		Expect(r.Cell(0, 1)).To(Equal("9"))
		Expect(r.Cell(2, 1)).To(Equal("100"))
		Expect(r.IsNull(3, 1)).To(BeTrue())
		Expect(r.Cell(3, 0)).To(Equal("c"))
	})

	It("sorts text descending without regard to case, NULL last", func() {
		r.SortBy(0, true) // c, b, A, NULL
		Expect(r.Cell(0, 0)).To(Equal("c"))
		Expect(r.Cell(2, 0)).To(Equal("A"))
		Expect(r.IsNull(3, 0)).To(BeTrue())
		Expect(r.Cell(3, 1)).To(Equal("100"))
	})
})

var _ = Describe("A result in the wide form for a heatmap", func() {
	It("takes the rows from the label column and every number column, in the order of the query", func() {
		r := &Result{Columns: []string{"database", "active", "note", "idle", "idle_in_tx"}}
		r.AddRow([]*string{sp("duo"), sp("3"), sp("x"), sp("10"), nil})
		r.AddRow([]*string{nil, sp("1"), sp("y"), sp("0"), sp("2")})
		rows, cols, vals := r.WideHeat(0)
		Expect(rows).To(Equal([]string{"duo", "(null)"}))
		Expect(cols).To(Equal([]string{"active", "idle", "idle_in_tx"}), "the text column note is left out")
		Expect(vals[0][:2]).To(Equal([]float64{3, 10}))
		Expect(math.IsNaN(vals[0][2])).To(BeTrue(), "a NULL has no value")
		Expect(vals[1]).To(Equal([]float64{1, 0, 2}))
	})

	It("gives nothing for a label column the result does not have", func() {
		rows, cols, vals := sample().WideHeat(5)
		Expect(rows).To(BeNil())
		Expect(cols).To(BeNil())
		Expect(vals).To(BeNil())
	})
})
