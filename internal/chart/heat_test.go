package chart

import (
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("BuildHeat", func() {
	Context("with days in the query's order and hours out of order", func() {
		var h *Heat
		BeforeEach(func() {
			var err error
			h, err = BuildHeat(
				[]string{"Mon", "Mon", "Tue", "Wed", "Tue"},
				[]string{"10", "9", "9", "14", "10"},
				[]float64{5, 3, 7, 1, 2})
			Expect(err).NotTo(HaveOccurred())
		})

		It("keeps the rows in their order", func() {
			Expect(h.Rows).To(Equal([]string{"Mon", "Tue", "Wed"}))
		})

		It("sorts numeric columns as numbers", func() {
			Expect(h.Cols).To(Equal([]string{"9", "10", "14"}))
		})

		It("puts every value in its cell", func() {
			v, ok := h.Value(0, 1)
			Expect(ok).To(BeTrue())
			Expect(v).To(BeNumerically("==", 5))
		})

		It("leaves a missing combination empty, not 0", func() {
			_, ok := h.Value(2, 0)
			Expect(ok).To(BeFalse())
		})

		It("knows the lowest and highest value and the filled cells", func() {
			Expect(h.Min).To(BeNumerically("==", 1))
			Expect(h.Max).To(BeNumerically("==", 7))
			Expect(h.Filled).To(Equal(5))
			Expect(h.Summed).To(BeFalse())
		})

		It("gives the share of a value between the lowest and highest", func() {
			Expect(h.Share(7)).To(BeNumerically("==", 1))
			Expect(h.Share(1)).To(BeNumerically("==", 0))
			Expect(h.Share(4)).To(BeNumerically("==", 0.5))
		})
	})

	It("adds up a pair that comes twice", func() {
		h, err := BuildHeat([]string{"a", "a"}, []string{"x", "x"}, []float64{2, 3})
		Expect(err).NotTo(HaveOccurred())
		v, _ := h.Value(0, 0)
		Expect(v).To(BeNumerically("==", 5))
		Expect(h.Summed).To(BeTrue())
		Expect(h.Share(5)).To(BeNumerically("==", 1), "all values equal: full colour")
	})

	Context("at its limits", func() {
		var rows, cols []string
		var vals []float64
		BeforeEach(func() {
			rows, cols, vals = nil, nil, nil
			for i := 0; i <= MaxHeatCols; i++ {
				rows = append(rows, "r")
				cols = append(cols, fmt.Sprintf("c%d", i))
				vals = append(vals, 1)
			}
		})

		It("refuses more than 50 columns", func() {
			_, err := BuildHeat(rows, cols, vals)
			Expect(err).To(MatchError(ContainSubstring("at most 50")))
		})

		It("takes 51 rows", func() {
			_, err := BuildHeat(cols, rows, vals)
			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses a result without rows", func() {
			_, err := BuildHeat(nil, nil, nil)
			Expect(err).To(HaveOccurred())
		})
	})
})

var _ = Describe("HeatColor", func() {
	It("runs one colour from light to full", func() {
		lo, hi := HeatColor(Color(0), 0), HeatColor(Color(0), 1)
		Expect(lo.A).To(BeNumerically("<", hi.A))
		Expect(hi.A).To(BeEquivalentTo(255))
		Expect(lo.R).To(Equal(hi.R))
	})

	It("switches to white text on dark cells", func() {
		Expect(HeatDark(0.2)).To(BeFalse())
		Expect(HeatDark(0.9)).To(BeTrue())
	})
})

var _ = Describe("Colour names", func() {
	It("has a name for every palette colour", func() {
		Expect(ColorNames).To(HaveLen(len(Palette)))
	})

	It("finds a colour by its name, in any case and with spaces", func() {
		Expect(ColorByName("green")).To(Equal(Palette[2]))
		Expect(ColorByName(" Green ")).To(Equal(Palette[2]))
		Expect(ColorIndex("brown")).To(Equal(9))
	})

	It("gives blue for an empty or unknown name", func() {
		Expect(ColorByName("")).To(Equal(Palette[0]))
		Expect(ColorByName("mauve")).To(Equal(Palette[0]))
	})
})
