package main

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/querylib"
	"QNibbler/internal/report"
	"QNibbler/internal/status"
)

var _ = Describe("The Report builder", func() {
	It("reads the ids of its tree", func() {
		for _, c := range []struct {
			id     string
			ch, en int
		}{{"", -1, -1}, {"c0", 0, -1}, {"c12/3", 12, 3}, {chapterID(4), 4, -1}, {entryID(2, 7), 2, 7}, {"x1", -1, -1}} {
			ch, en := parseID(c.id)
			Expect([]int{ch, en}).To(Equal([]int{c.ch, c.en}), c.id)
		}
	})

	It("labels a query with what the report does with it", func() {
		n := &querylib.Node{Name: "Dead rows", SQL: "select 1", GraphType: "bar"}
		Expect(entryLabel(&report.Entry{Query: 1}, n)).To(Equal("Dead rows"))
		Expect(entryLabel(&report.Entry{Query: 1, Title: "Mine", Show: report.ShowChart, Rows: 5, Status: &status.Rule{}}, n)).
			To(Equal("Mine  · chart · 5 rows · own status"))
		Expect(entryLabel(&report.Entry{Query: 1, Show: report.ShowTable}, &querylib.Node{Name: "No chart", SQL: "select 1"})).
			To(Equal("No chart"), "table is all a query without a chart can show")
		Expect(entryLabel(&report.Entry{Query: 1}, nil)).To(ContainSubstring("no longer in the library"))
		Expect(entryLabel(&report.Entry{Query: 1}, &querylib.Node{Name: "Detail", SQL: "select {x}"})).To(ContainSubstring("cannot run"))
	})

	It("searches the queries to add on every word, in any order", func() {
		items := []pickItem{
			{node: &querylib.Node{Name: "Blocked sessions"}, path: "Built-in / Activity / Blocked sessions"},
			{node: &querylib.Node{Name: "Dead rows", Description: "vacuum lagging"}, path: "Mine / Dead rows"},
		}
		Expect(filterPicks(items, "")).To(HaveLen(2))
		Expect(filterPicks(items, "sessions ACTIVITY")).To(HaveLen(1))
		Expect(filterPicks(items, "vacuum")[0].path).To(Equal("Mine / Dead rows"), "the description counts")
		Expect(filterPicks(items, "vacuum activity")).To(BeEmpty())
	})

	It("counts queries in words", func() {
		Expect(countWord(1, "query", "queries")).To(Equal("1 query"))
		Expect(countWord(3, "query", "queries")).To(Equal("3 queries"))
	})

	It("puts only the first line of the advice in the status bar", func() {
		Expect(firstLine("Run VACUUM.\nThen check autovacuum.")).To(Equal("Run VACUUM."))
		Expect(firstLine("  one line  ")).To(Equal("one line"))
	})

	It("offers a title for a copy", func() {
		Expect(copyTitle("Health report")).To(Equal("My health report"))
		Expect(copyTitle("Überblick")).To(Equal("My überblick"))
		Expect(copyTitle("")).To(Equal("My report"))
	})

	It("says a status rule in words", func() {
		Expect(describeRule(nil)).To(Equal("no status"))
		Expect(describeRule(&status.Rule{Column: "pct_used", WarnAbove: fp(75), CritAbove: fp(90)})).
			To(Equal("warning above 75, critical above 90 (pct_used)"))
		Expect(describeRule(&status.Rule{Column: "ssl", WarnEquals: sp("off")})).To(Equal("warning when off (ssl)"))
		Expect(describeRule(&status.Rule{CritIfRows: true})).To(Equal("critical when there are rows"))
		Expect(describeRule(&status.Rule{Col: 2, WarnAbove: fp(1)})).To(Equal("a custom rule"))
	})

	It("starts an own rule from a copy of the query's rule", func() {
		q := &status.Rule{Column: "x", WarnAbove: fp(1), Message: "query advice"}
		c := copyRule(q)
		Expect(c).To(Equal(q))
		c.Message = "mine"
		*c.WarnAbove = 5
		Expect(q.Message).To(Equal("query advice"), "the query keeps its rule")
		Expect(*q.WarnAbove).To(BeNumerically("==", 1))
		Expect(copyRule(nil)).To(BeNil())
	})

	It("compares rules on everything, the advice too", func() {
		a := &status.Rule{Column: "x", WarnAbove: fp(1), Message: "one"}
		Expect(sameRule(a, &status.Rule{Column: "x", WarnAbove: fp(1), Message: "one"})).To(BeTrue())
		Expect(sameRule(a, &status.Rule{Column: "x", WarnAbove: fp(1), Message: "two"})).To(BeFalse())
		Expect(sameRule(nil, nil)).To(BeTrue())
		Expect(sameRule(a, nil)).To(BeFalse())
	})
})

var _ = Describe("Deleting a query that a report uses", func() {
	It("names the reports, at most three", func() {
		Expect(reportUseText(nil)).To(BeEmpty())
		Expect(reportUseText([]report.Use{{Report: "Weekly", Chapter: "Vacuum"}})).
			To(ContainSubstring("Used in the report Weekly (chapter Vacuum)."))
		many := reportUseText([]report.Use{{Report: "A", Chapter: "1"}, {Report: "B", Chapter: "2"}, {Report: "C", Chapter: "3"}, {Report: "D", Chapter: "4"}, {Report: "E", Chapter: "5"}})
		Expect(many).To(ContainSubstring("the reports A (chapter 1), B (chapter 2), C (chapter 3), and 2 more."))
	})
})

var _ = Describe("The Advisor", func() {
	own := func() *querylib.Library {
		l, err := querylib.Parse([]byte(`{"next_id": 1004, "queries": [{"name": "Mine", "children": [
			{"name": "Rated", "query_id": 1001, "sql": "select 1 as x", "status": {"warn_if_rows": true}},
			{"name": "Copy of built-in", "query_id": 1002, "sql": "select current_setting('ssl') as ssl", "status": {"column": "ssl", "warn_equals": "off"}},
			{"name": "Needs a row", "query_id": 1003, "sql": "select {x}", "status": {"warn_if_rows": true}}]}]}`), "test")
		Expect(err).NotTo(HaveOccurred())
		return l
	}

	It("runs every query with a status rule, yours first, each SQL once, none with parameters", func() {
		builtin := querylib.Starter()
		def, n := advisorDefinition(own(), builtin)
		Expect(def.Groups[0].Title).To(Equal("Mine"))
		var titles []string
		for _, c := range def.Groups[0].Checks {
			titles = append(titles, c.Title)
		}
		Expect(titles).To(Equal([]string{"Rated", "Copy of built-in"}))
		Expect(n).To(Equal(2+15-1), "the 15 built-in rules, less the SSL one that is the same SQL")
		for _, g := range def.Groups[1:] {
			for _, c := range g.Checks {
				Expect(c.Rule).NotTo(BeNil())
				Expect(c.Query).NotTo(BeNil())
			}
		}
	})

	It("runs the built-in rules once when there is no own library", func() {
		lib := querylib.Starter()
		_, n := advisorDefinition(lib, querylib.Starter())
		Expect(n).To(Equal(15))
	})

	It("knows where to look further, with the tree path", func() {
		def, _ := advisorDefinition(own(), querylib.Starter())
		found := false
		for _, g := range def.Groups {
			for _, c := range g.Checks {
				if c.Title == "Connection usage" {
					Expect(c.See).To(Equal("Built-in / Overview / Connections per database"))
					Expect(c.SeeQuery).NotTo(BeNil())
					found = true
				}
			}
		}
		Expect(found).To(BeTrue())
	})
})

var _ = Describe("Exporting a report for QNReporter", func() {
	It("lists what was left out, one line each", func() {
		Expect(leftText([]report.Left{{Chapter: "A", Title: "Detail", Why: "needs {name} parameters"},
			{Chapter: "B", Title: "Gone", Why: "no longer in the library"}})).
			To(Equal("\n• A / Detail: needs {name} parameters\n• B / Gone: no longer in the library"))
		Expect(leftText(nil)).To(BeEmpty())
	})
})
