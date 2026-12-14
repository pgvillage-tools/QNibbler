package chart

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("NiceScale", func() {
	It("rounds the axis to nice numbers", func() {
		s := NiceScale([]float64{3, 97.4}, 5)
		Expect(s.Min).To(BeNumerically("==", 0))
		Expect(s.Max).To(BeNumerically("==", 100))
		Expect(s.Step).To(BeNumerically("==", 25))
	})

	It("takes in negative values and keeps zero inside", func() {
		s := NiceScale([]float64{-12, 40}, 5)
		Expect(s.Min).To(BeNumerically("<=", -12))
		Expect(s.Max).To(BeNumerically(">=", 40))
		Expect(s.Pos(0)).To(BeNumerically(">", 0))
	})

	It("gives 0 to 1 without values", func() {
		Expect(NiceScale(nil, 5).Max).To(BeNumerically("==", 1))
	})

	It("has ticks up to the largest value", func() {
		ticks := NiceScale([]float64{0.3}, 4).Ticks()
		Expect(len(ticks)).To(BeNumerically(">=", 2))
		Expect(ticks[len(ticks)-1]).To(BeNumerically(">=", 0.3))
	})
})

var _ = DescribeTable("FormatValue",
	func(v float64, want string) { Expect(FormatValue(v)).To(Equal(want)) },
	Entry("zero", 0.0, "0"),
	Entry("a whole number", 12.0, "12"),
	Entry("a half", 0.5, "0.5"),
	Entry("thousands", 12500.0, "12.5k"),
	Entry("millions", 1234567.0, "1.23M"),
	Entry("billions", 3e9, "3G"),
	Entry("two decimals", 99.25, "99.25"),
	Entry("a small value", 0.025, "0.025"),
	Entry("another small value", 0.075, "0.075"),
)

var _ = Describe("Slices and Donut", func() {
	labels := []string{"a", "b", "c", "d", "neg", "zero"}
	values := []float64{1, 5, 3, 1, -4, 0}

	It("keeps the largest slices and takes the rest together as Other", func() {
		sl := Slices(labels, values, 3)
		Expect(sl).To(HaveLen(3))
		Expect(sl[0].Label).To(Equal("b"))
		Expect(sl[2].Label).To(Equal("Other"))
		Expect(sl[2].Value).To(BeNumerically("==", 2))
	})

	It("gives shares that add up to 1", func() {
		sum := 0.0
		for _, s := range Slices(labels, values, 3) {
			sum += s.Share
		}
		Expect(sum).To(BeNumerically("~", 1, 1e-9))
	})

	It("paints a ring with a transparent hole", func() {
		img := Donut(Slices(labels, values, 3), 64, 0.5)
		_, _, _, hole := img.At(32, 32).RGBA()
		_, _, _, ring := img.At(32, 4).RGBA()
		Expect(hole).To(BeZero(), "the hole should be transparent")
		Expect(ring).NotTo(BeZero(), "the ring should be painted")
	})

	It("gives no slices when all values are zero", func() {
		Expect(Slices(labels[:1], []float64{0}, 5)).To(BeNil())
	})
})

var _ = Describe("The axis of a percentage column", func() {
	It("knows percentage columns by their name", func() {
		for _, n := range []string{"cache_hit_pct", "pct_to_wraparound", "Percent free", "dead %"} {
			Expect(IsPercent(n)).To(BeTrue(), n)
		}
		Expect(IsPercent("size_mb")).To(BeFalse())
	})

	It("goes up to 100, so 0% looks like nothing", func() {
		Expect(ValueScale("pct_to_wraparound", []float64{0, 0, 0}, 5).Max).To(BeNumerically("==", 100))
		Expect(ValueScale("cache_hit_pct", []float64{98.1, 99.9}, 5).Max).To(BeNumerically("==", 100))
	})

	It("leaves other columns, and percentages beyond 0–100, to the data", func() {
		Expect(ValueScale("size_mb", []float64{0, 0.5}, 5).Max).To(BeNumerically("<", 100))
		Expect(ValueScale("growth_pct", []float64{-20, 250}, 5).Max).To(BeNumerically(">=", 250))
	})
})
