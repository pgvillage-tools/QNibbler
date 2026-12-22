package optsql

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const sessions = "select usename, datname from pg_stat_activity\nwhere true\n" +
	"[[and usename = {username}]]\n[[and datname = {database}]]"

var _ = Describe("Optional parts", func() {
	It("lists the required and the optional parameters in order", func() {
		req, opt := Names(sessions)
		Expect(req).To(BeEmpty())
		Expect(opt).To(Equal([]string{"username", "database"}))
		req, opt = Names("select * from t where a = {a} [[and b = {b}]] [[and c = {a}]]")
		Expect(req).To(Equal([]string{"a"}))
		Expect(opt).To(Equal([]string{"b"}), "a is required, also where it is in a part")
		Expect(Has(sessions)).To(BeTrue())
		Expect(Has("select 1")).To(BeFalse())
	})

	It("keeps a part with a value, without its brackets, and fills the value safely", func() {
		Expect(Build(sessions, map[string]string{"username": "bob", "database": ""})).To(Equal(
			"select usename, datname from pg_stat_activity\nwhere true\nand usename = 'bob'\n"))
		Expect(Build(sessions, map[string]string{"username": "o'brien", "database": "sales"})).To(Equal(
			"select usename, datname from pg_stat_activity\nwhere true\nand usename = 'o''brien'\nand datname = 'sales'"))
	})

	It("leaves out every part without a value, so the query shows everything", func() {
		Expect(Build(sessions, nil)).To(Equal("select usename, datname from pg_stat_activity\nwhere true\n\n"))
		Expect(Build(sessions, map[string]string{"username": "   "})).NotTo(ContainSubstring("usename ="), "only spaces is no value")
	})

	It("leaves out a part with two names when one has no value", func() {
		Expect(Build("select 1 [[where a = {a} and b = {b}]]", map[string]string{"a": "x"})).To(Equal("select 1 "))
		Expect(Build("select 1 [[where a = {a} and b = {b}]]", map[string]string{"a": "x", "b": "y"})).
			To(Equal("select 1 where a = 'x' and b = 'y'"))
	})

	It("needs a value for a name outside double brackets", func() {
		_, err := Build("select * from t where a = {a} [[and b = {b}]]", map[string]string{"b": "1"})
		Expect(err).To(MatchError(ContainSubstring("{a} needs a value")))
		Expect(Build("select * from t where a = {a}", map[string]string{"a": "1"})).To(Equal("select * from t where a = '1'"))
	})

	It("fills a name for a name with {name:ident}", func() {
		Expect(Build("select * from pg_tables [[where tablename = {t}]] [[order by {col:ident}]]",
			map[string]string{"col": "size"})).To(Equal(`select * from pg_tables  order by "size"`))
	})

	DescribeTable("leaves PostgreSQL's own brackets and quoted text alone",
		func(sql string) {
			Expect(Build(sql, nil)).To(Equal(sql))
			req, opt := Names(sql)
			Expect(append(req, opt...)).To(BeEmpty())
		},
		Entry("an array subscript", "select tags[1] from t"),
		Entry("a nested array", "select ARRAY[[1,2],[3,4]]"),
		Entry("in a string", "select '[[and a = {a}]]'"),
		Entry("in a quoted name", `select 1 as "[[{a}]]"`),
		Entry("in a line comment", "select 1 -- [[and a = {a}]]"),
		Entry("in a block comment", "select 1 /* [[and a = {a}]] */"),
		Entry("in a dollar-quoted body", "select $x$ [[and a = {a}]] $x$"),
	)

	It("finds the end of a part past strings and comments inside it", func() {
		Expect(Build("select 1 [[where a = {a} and b <> ']]' /* ]] */]] limit 1", map[string]string{"a": "x"})).
			To(Equal("select 1 where a = 'x' and b <> ']]' /* ]] */ limit 1"))
		Expect(Build("select ARRAY[[1,2]] [[where a = {a}]]", nil)).To(Equal("select ARRAY[[1,2]] "))
	})

	It("says where a part has no end", func() {
		_, err := Build("select 1\nwhere true\n[[and a = {a}", map[string]string{"a": "x"})
		Expect(err).To(MatchError("line 3: [[ without ]] (an optional part ends with ]])"))
		req, opt := Names("select 1 [[and a = {a}")
		Expect(req).To(Equal([]string{"a"}), "then the name is asked as required")
		Expect(opt).To(BeEmpty())
	})

	It("does not let a value bring in brackets or names of its own", func() {
		Expect(Build("select 1 [[where a = {a}]]", map[string]string{"a": "{b}]] or true [[x"})).
			To(Equal("select 1 where a = '{b}]] or true [[x'"))
	})

	It("puts each part on a line of its own after Format, moving only whitespace", func() {
		formatted := "SELECT usename\nFROM pg_stat_activity\nWHERE TRUE[[\n    AND usename = {username}]][[\n    AND datname = {database}]]\nORDER BY 1"
		Expect(Layout(formatted)).To(Equal("SELECT usename\nFROM pg_stat_activity\nWHERE TRUE\n    [[AND usename = {username}]]\n    [[AND datname = {database}]]\nORDER BY 1"))
		Expect(Layout("select 1 [[where a = {a}]]")).To(Equal("select 1 [[where a = {a}]]"), "a part on one line stays")
		Expect(Layout("select ARRAY[[1,2]]")).To(Equal("select ARRAY[[1,2]]"))
	})
})
