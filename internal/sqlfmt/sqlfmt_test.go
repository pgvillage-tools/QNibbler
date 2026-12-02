package sqlfmt

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// collectSQL walks any JSON and returns every "sql" string in it.
func collectSQL(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if s, ok := val.(string); ok && k == "sql" {
				*out = append(*out, s)
				continue
			}
			collectSQL(val, out)
		}
	case []any:
		for _, val := range x {
			collectSQL(val, out)
		}
	}
}

// shippedSQL is every SQL text of the built-in library and the health checks.
func shippedSQL() []string {
	var all []string
	for _, f := range []string{"../querylib/starter.json", "../report/checks.json"} {
		b, err := os.ReadFile(f)
		if err != nil {
			panic(err)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			panic(fmt.Sprintf("%s: %v", f, err))
		}
		collectSQL(v, &all)
	}
	return all
}

// short is the first line of an SQL text, for the name of a spec.
func short(sql string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(sql), "\n", 2)[0])
	if len(line) > 50 {
		line = line[:50] + "…"
	}
	return line
}

var _ = Describe("Formatting the shipped queries", func() {
	all := shippedSQL()

	It("finds at least 60 of them", func() {
		Expect(len(all)).To(BeNumerically(">=", 60))
	})

	for i, sql := range all {
		sql := sql
		It(fmt.Sprintf("formats query %d (%s) the same twice, without trailing spaces", i+1, short(sql)), func() {
			out, err := Format(sql)
			Expect(err).NotTo(HaveOccurred(), sql)
			again, err := Format(out)
			Expect(err).NotTo(HaveOccurred())
			Expect(again).To(Equal(out), "not idempotent")
			Expect(out).NotTo(ContainSubstring("  \n"))
			Expect(out).NotTo(HaveSuffix(" "))
		})
	}
})

var _ = Describe("Format", func() {
	It("lays out clauses, conditions and subqueries", func() {
		got, err := Format("select a, b as bee, count(*) from t join u on u.id = t.id and u.x > 1 where a between 1 and 2 and b in (select x from y where z = 'a  b') group by a, b order by 1 desc limit 5")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(`SELECT a,
       b AS bee,
       count(*)
FROM t
JOIN u ON u.id = t.id
    AND u.x > 1
WHERE a BETWEEN 1 AND 2
    AND b IN (
        SELECT x
        FROM y
        WHERE z = 'a  b'
    )
GROUP BY a, b
ORDER BY 1 DESC
LIMIT 5`))
	})

	It("keeps literals, quoted names, parameters and comments as they are", func() {
		got, err := Format("select 'select  from' , \"Mixed Case\" , $$ where  x $$, E'a\\'b', $1, -1, x::int -- note  here\nfrom t /* keep   this */ where n<>-2")
		Expect(err).NotTo(HaveOccurred())
		for _, s := range []string{"'select  from'", `"Mixed Case"`, "$$ where  x $$", `E'a\'b'`, "$1", "-1", "x::int", "-- note  here", "/* keep   this */", "<> -2"} {
			Expect(got).To(ContainSubstring(s))
		}
		Expect(got).To(ContainSubstring("-- note  here\nFROM"), "a line comment must end its line")
	})

	It("keeps functions, FILTER and {name} parameters together", func() {
		got, err := Format("select left(query, 10), count(*) filter (where not granted), rows from t where s = {schemaname} and n = {table_name:ident}")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(`SELECT left(query, 10),
       count(*) FILTER (WHERE NOT granted),
       rows
FROM t
WHERE s = {schemaname}
    AND n = {table_name:ident}`))
	})

	It("lays out CASE, and keeps a nested CASE on one line", func() {
		got, err := Format("select a, case when x then 'y' when z then 'w' else coalesce(case when q then 1 end, 0)::text end as c from t")
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(`SELECT a,
       CASE
           WHEN x THEN 'y'
           WHEN z THEN 'w'
           ELSE COALESCE(CASE WHEN q THEN 1 END, 0)::text
       END AS c
FROM t`))
	})

	DescribeTable("copes with",
		func(in string) {
			_, err := Format(in)
			Expect(err).NotTo(HaveOccurred())
		},
		Entry("nothing", ""),
		Entry("spaces", "   "),
		Entry("a lone SELECT", "select"),
		Entry("an open parenthesis", "select ("),
		Entry("a closing parenthesis", "select )"),
		Entry("an unterminated literal", "select 'unterminated"),
		Entry("an open dollar quote", "select $tag$ open"),
		Entry("two statements", "select a from t; select b from u;"),
		Entry("WITH", "with x as (select 1) select * from x"),
		Entry("CASE", "select case when a then 'x' else 'y' end from t"),
		Entry("FILTER and OVER", "select count(*) filter (where a) over (partition by b order by c) from t"),
		Entry("all kinds of joins", "select * from t left outer join u using (id) cross join v natural join w"),
		Entry("arrays, casts and EXTRACT", "select array[1,2], a[1], coalesce(a, b), cast(a as text), extract(epoch from now())"),
		Entry("VALUES", "select * from (values (1), (2)) v(x)"),
		Entry("EXPLAIN ANALYZE", "explain analyze select 1"),
		Entry("UNION ALL", "select a from t union all select b from u order by 1"),
		Entry("OR with parentheses", "select x from t where a = 1 or (b = 2 and c = 3)"),
		Entry("comments only around", "select /* c */ 1 -- end"),
		Entry("{name} parameters and an array literal", "select * from t where a = {col} and b = {name:ident} and c = '{1,2}'"),
	)
})

var _ = DescribeTable("Same",
	func(a, b string, same bool) { Expect(Same(a, b)).To(Equal(same)) },
	Entry("only the layout differs", "select a from t", "SELECT a\nFROM   t", true),
	Entry("another column", "select a from t", "select b from t", false),
	Entry("a literal in another case", "select 'a'", "select 'A'", false),
	Entry("a quoted name in another case", `select "A"`, `select "a"`, false),
	Entry("an extra condition", "select a from t", "select a from t where 1=1", false),
	Entry("a comment somewhere else", "select -- x\n1", "select 1 -- x", false),
)
