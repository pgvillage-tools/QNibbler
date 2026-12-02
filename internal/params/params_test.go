package params

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var row = Row{
	Columns: []string{"oid", "usename", "schemaname", "tablename", "note", "Mixed"},
	Values:  []string{"16384", "robert", "Sales", `Order "items"`, "", "x"},
	Nulls:   []bool{false, false, false, false, true, false},
}

var _ = Describe("Fill", func() {
	DescribeTable("puts the values of the row in the SQL",
		func(in, want string) {
			got, err := Fill(in, row)
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(want))
		},
		Entry("a text value as a literal",
			"select * from pg_tables where tableowner = {usename}",
			"select * from pg_tables where tableowner = 'robert'"),
		Entry("a number as a literal too",
			"select relname from pg_class where relowner = {oid}",
			"select relname from pg_class where relowner = '16384'"),
		Entry("names as quoted identifiers",
			"select count(*) from {schemaname:ident}.{tablename:ident}",
			`select count(*) from "Sales"."Order ""items"""`),
		Entry("NULL as NULL", "select {note} is null", "select NULL is null"),
		Entry("names in any case", "select {MIXED}, {mixed}", "select 'x', 'x'"),
		Entry("not in literals, quoted identifiers or comments",
			"select '{usename}', \"{usename}\" -- {usename}\n, {usename}",
			"select '{usename}', \"{usename}\" -- {usename}\n, 'robert'"),
		Entry("not in nested block comments",
			"select /* {oid} /* nested {oid} */ */ {oid}", "select /* {oid} /* nested {oid} */ */ '16384'"),
		Entry("not in dollar quotes",
			"select $$ {oid} $$, $q$ {oid} $q$, {oid}", "select $$ {oid} $$, $q$ {oid} $q$, '16384'"),
		Entry("not in arrays or braces that are no name",
			"select '{1,2}'::int[], array[1] @> '{1}', { oid }", "select '{1,2}'::int[], array[1] @> '{1}', { oid }"),
		Entry("not in an escape string",
			"select e'it\\'s {oid}', {oid}", "select e'it\\'s {oid}', '16384'"),
	)

	It("quotes a value with a quote in it, so it cannot break out", func() {
		evil := Row{Columns: []string{"v"}, Values: []string{"x'; drop table t; --"}}
		got, err := Fill("select * from t where c = {v}", evil)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal("select * from t where c = 'x''; drop table t; --'"))
	})

	DescribeTable("refuses",
		func(in string) {
			_, err := Fill(in, row)
			Expect(err).To(HaveOccurred())
		},
		Entry("an unknown column", "select {nope}"),
		Entry("NULL as an identifier", "select {note:ident}"),
		Entry("an unknown kind", "select {oid:raw}"),
	)

	It("lists the columns of the row when a name is unknown", func() {
		_, err := Fill("select {nope}", row)
		Expect(err).To(MatchError(ContainSubstring("usename")))
	})
})

var _ = Describe("Text and Names", func() {
	It("fills a title, leaving unknown names", func() {
		Expect(Text("Tables of {usename} ({oid}), {note}, {unknown}", row)).To(Equal("Tables of robert (16384), NULL, {unknown}"))
	})

	It("lists the names in the SQL once each, not those in literals", func() {
		Expect(Names("select {a}, {b:ident}, '{c}', {a}")).To(Equal([]string{"a", "b"}))
	})
})
