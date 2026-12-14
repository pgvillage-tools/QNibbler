package status

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/resultset"
)

func sp(s string) *string  { return &s }
func f(v float64) *float64 { return &v }

var _ = Describe("A status rule", func() {
	var r *resultset.Result
	BeforeEach(func() {
		r = &resultset.Result{Columns: []string{"database", "cache_hit_pct"}}
		r.AddRow([]*string{sp("app"), sp("99.5")})
		r.AddRow([]*string{sp("shop"), sp("85.10")})
		r.AddRow([]*string{sp("empty"), nil})
	})

	It("finds its column by name, in any case", func() {
		st, why := Evaluate(&Rule{Column: "Cache_Hit_Pct", WarnBelow: f(99), CritBelow: f(90)}, r)
		Expect(st).To(Equal(Crit))
		Expect(why).To(Equal("shop: cache_hit_pct = 85.10 (below 90)"))
	})

	It("still finds its column by position, as in the old checks file", func() {
		st, _ := Evaluate(&Rule{Col: 1, WarnBelow: f(99)}, r)
		Expect(st).To(Equal(Warn))
	})

	It("says when its column is not in the result", func() {
		st, why := Evaluate(&Rule{Column: "hit_ratio", WarnBelow: f(99)}, r)
		Expect(st).To(Equal(Error))
		Expect(why).To(ContainSubstring(`"hit_ratio" is not in the result`))
	})

	It("is OK when nothing crosses a threshold, and skips NULL", func() {
		st, why := Evaluate(&Rule{Column: "cache_hit_pct", WarnBelow: f(50)}, r)
		Expect(st).To(Equal(OK))
		Expect(why).To(BeEmpty())
	})

	It("looks at rows for a rule without a column", func() {
		st, why := Evaluate(&Rule{WarnIfRows: true}, r)
		Expect(st).To(Equal(Warn))
		Expect(why).To(Equal("3 findings"))
		two := 2
		st, why = Evaluate(&Rule{WarnAboveRows: &two}, r)
		Expect(st).To(Equal(Warn))
		Expect(why).To(Equal("3 rows (more than 2)"))
	})

	It("gives Info without a rule", func() {
		st, _ := Evaluate(nil, r)
		Expect(st).To(Equal(Info))
	})

	It("knows when it decides nothing", func() {
		Expect((*Rule)(nil).IsEmpty()).To(BeTrue())
		Expect((&Rule{Message: "only advice"}).IsEmpty()).To(BeTrue())
		Expect((&Rule{WarnIfRows: true}).IsEmpty()).To(BeFalse())
		Expect((&Rule{Column: "x", WarnEquals: sp("off")}).HasValueRule()).To(BeTrue())
	})

	It("is written with the column by name only", func() {
		b, err := json.Marshal(&Rule{Column: "dead_pct", WarnAbove: f(20)})
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal(`{"column":"dead_pct","warn_above":20}`))
	})
})

var _ = Describe("An empty rule", func() {
	It("gives Info, like no rule (\"No status\" in a report)", func() {
		r := &resultset.Result{Columns: []string{"x"}}
		r.AddRow([]*string{nil})
		st, why := Evaluate(&Rule{Message: "only advice"}, r)
		Expect(st).To(Equal(Info))
		Expect(why).To(BeEmpty())
	})
})

var _ = Describe("Statuses", func() {
	It("have a label and a CSS class, and order by seriousness", func() {
		Expect(Crit.String()).To(Equal("Critical"))
		Expect(Warn.Class()).To(Equal("warn"))
		Expect(Worse(Warn, Crit)).To(Equal(Crit))
		Expect(Worse(Error, OK)).To(Equal(Error))
	})
})
