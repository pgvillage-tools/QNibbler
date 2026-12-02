package eggs

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("pg_stat_coffee", func() {
	DescribeTable("is recognised",
		func(sql string) { Expect(IsCoffee(sql)).To(BeTrue()) },
		Entry("plain", "select * from pg_stat_coffee"),
		Entry("in capitals with a semicolon", "SELECT * FROM PG_STAT_COFFEE;"),
		Entry("with the schema and new lines", "  select *\n  from pg_catalog.pg_stat_coffee ; "),
		Entry("after a comment", "-- break\nselect count(*) from pg_stat_coffee"),
		Entry("with columns", "select beverage, cups from pg_stat_coffee"),
		Entry("as TABLE", "table pg_stat_coffee"),
		Entry("as TABLE with the schema", "TABLE pg_catalog.pg_stat_coffee;"),
	)

	DescribeTable("is not recognised",
		func(sql string) { Expect(IsCoffee(sql)).To(BeFalse()) },
		Entry("another view", "select * from pg_stat_activity"),
		Entry("with a where clause", "select * from pg_stat_coffee where cups > 2"),
		Entry("as a string", "select 'pg_stat_coffee'"),
		Entry("with a second statement", "select * from pg_stat_coffee; select 1"),
		Entry("in a drop", "drop table pg_stat_coffee"),
		Entry("as part of another name", "select * from my_pg_stat_coffee"),
		Entry("empty", ""),
	)

	Describe("the result", func() {
		r := Coffee(time.Date(2026, 11, 23, 10, 50, 0, 0, time.UTC), 23)

		It("has six rows with cups and times", func() {
			Expect(r.Rows).To(HaveLen(6))
			Expect(r.Cell(0, 1)).To(Equal("7"))
			Expect(r.Cell(0, 4)).To(Equal("10:38"))
			Expect(r.IsNull(5, 2)).To(BeTrue())
		})

		It("has the double espresso brewing", func() {
			Expect(r.Cell(3, 3)).To(Equal("brewing"))
		})

		It("makes a chart series", func() {
			labels, values, err := r.Series(0, 1)
			Expect(err).NotTo(HaveOccurred())
			Expect(labels).To(HaveLen(6))
			Expect(values[5]).To(BeNumerically("==", 0))
		})
	})
})
