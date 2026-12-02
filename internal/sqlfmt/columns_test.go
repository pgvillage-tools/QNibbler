package sqlfmt

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = DescribeTable("The column names of a SELECT",
	func(sql string, want []string) {
		got, ok := SelectColumns(sql)
		Expect(got).To(Equal(want))
		Expect(ok).To(Equal(want != nil))
	},
	Entry("with an alias", "SELECT application_name, COUNT(*) AS active_sessions FROM pg_stat_activity",
		[]string{"application_name", "active_sessions"}),
	Entry("as PostgreSQL names them",
		"select a.x, b.\"Y\", count(*) n, sum(z)::int, now() - t AS age, 1+2, case when a then 1 end, x::text from t",
		[]string{"x", "Y", "n", "sum", "age", "?column?", "case", "x"}),
	Entry("after WITH and DISTINCT ON", "with q as (select 1 as a) select distinct on (b) b, c as \"My Col\" from q order by 1",
		[]string{"b", "My Col"}),
	Entry("of functions", "select left(query, 10), coalesce(a, b) from t", []string{"left", "coalesce"}),
	Entry("unknown for *", "select * from t", nil),
	Entry("unknown for t.*", "select t.* from t", nil),
	Entry("none for an UPDATE", "update t set a = 1", nil),
	Entry("with a subquery and a comment", "select (select max(x) from y) as m, a -- note\n, b from t", []string{"m", "a", "b"}),
)

var _ = DescribeTable("Parameters like $1",
	func(sql string, want bool) { Expect(HasParams(sql)).To(Equal(want)) },
	Entry("in a condition", "select * from t where id = $1", true),
	Entry("not in a literal or a comment", "select '$1' from t -- $2", false),
	Entry("not in a dollar quote or a {name}", "select $$ $1 $$, {col} from t", false),
	Entry("in an UPDATE", "update t set a = $2 where b = $1", true),
	Entry("none", "select price from t where p > 1", false),
)
