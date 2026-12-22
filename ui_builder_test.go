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

var _ = Describe("Importing a report file", func() {
	It("says where it came from, the new title and where the copies are", func() {
		b := &report.Bundle{Generator: "QNibbler 2.15.0", Exported: "2026-12-21T15:30:00+01:00",
			Report: &report.Spec{Title: "Weekly"}}
		im := &report.Imported{Queries: 3, Folder: &querylib.Node{Name: "Imported · Weekly"},
			Report: &report.Spec{Title: "Weekly (2)", Chapters: []*report.Chapter{{Title: "A", Queries: []*report.Entry{{Query: 1}, {Query: 2}}}}}}
		text := importText(b, im, "/tmp/weekly.qnr")
		Expect(text).To(HavePrefix("From /tmp/weekly.qnr, made by QNibbler 2.15.0 on 2026-12-21 15:30."))
		Expect(text).To(ContainSubstring("Report: Weekly (2), 1 chapter, 2 entries."))
		Expect(text).To(ContainSubstring(`("Weekly" already exists, so it got a new title.)`))
		Expect(text).To(ContainSubstring(`Queries: 3 queries copied into the folder "Imported · Weekly"`))
	})
})

var _ = Describe("The Add queries tree", func() {
	var t *pickTree
	BeforeEach(func() {
		builtin, err := querylib.Parse([]byte(`{"queries": [{"name": "Activity", "children": [
			{"name": "Blocked sessions", "query_id": 1, "sql": "select 1"},
			{"name": "Session detail", "query_id": 2, "sql": "select {pid}"}]}]}`), querylib.BuiltinSource)
		Expect(err).NotTo(HaveOccurred())
		own, err := querylib.Parse([]byte(`{"next_id": 1010, "queries": [{"name": "Mine", "children": [
			{"name": "Dead rows", "query_id": 1001, "sql": "select 1", "description": "vacuum lagging"},
			{"name": "Deeper", "children": [
				{"name": "Bloat", "query_id": 1002, "sql": "select 2"},
				{"name": "Row detail", "query_id": 1003, "sql": "select {id}"}]},
			{"name": "Sizes", "query_id": 1004, "sql": "select 4"}]}]}`), "own")
		Expect(err).NotTo(HaveOccurred())
		t = newPickTree(builtin, own, func(id int) bool { return id == 1004 })
	})
	// id is the tree id of a path (the ids themselves are internal)
	id := func(path string) string {
		for k, p := range t.nodes {
			if p.path == path {
				return k
			}
		}
		Fail("no " + path)
		return ""
	}
	names := func(ns []*querylib.Node) []string {
		var out []string
		for _, n := range ns {
			out = append(out, n.Name)
		}
		return out
	}

	It("shows the built-in queries, then yours, as in the main window", func() {
		Expect(t.children("")).To(Equal([]string{"b", id("Mine")}))
		Expect(t.label("b")).To(Equal("Built-in"))
		Expect(t.label(id("Built-in / Activity / Session detail"))).To(ContainSubstring("needs a master row"))
		Expect(t.label(id("Mine / Sizes"))).To(ContainSubstring("already in this report"))
	})

	It("ticks every query of a folder and its subfolders, but not the greyed ones", func() {
		t.tick(id("Mine"), true)
		Expect(names(t.chosen())).To(Equal([]string{"Dead rows", "Bloat", "Sizes"}))
		Expect(t.skipped()).To(Equal(1), "Row detail needs a master row")
		Expect(t.label(id("Mine"))).To(Equal("Mine"), "all ticked: no count")
	})

	It("says how much of a folder is ticked", func() {
		t.tick(id("Mine / Deeper / Bloat"), true)
		Expect(t.label(id("Mine"))).To(Equal("Mine  (1 of 3)"))
		Expect(t.label(id("Mine / Deeper"))).To(Equal("Deeper"), "its only query that can run is ticked")
		Expect(t.skipped()).To(Equal(1), "Deeper is wholly ticked, so its greyed query was left out")
		t.tick(id("Mine / Deeper / Bloat"), false)
		Expect(t.label(id("Mine"))).To(Equal("Mine"))
		Expect(t.skipped()).To(Equal(0))
	})

	It("adds in the order of the tree, not of the ticking", func() {
		t.tick(id("Mine / Sizes"), true)
		t.tick(id("Built-in / Activity / Blocked sessions"), true)
		t.tick(id("Mine / Dead rows"), true)
		Expect(names(t.chosen())).To(Equal([]string{"Blocked sessions", "Dead rows", "Sizes"}))
		t.none()
		Expect(t.chosen()).To(BeEmpty())
	})

	It("searches on every word of the path or description, opens the folders and keeps the ticks", func() {
		t.tick(id("Built-in / Activity / Blocked sessions"), true)
		open := t.search("VACUUM mine")
		Expect(open).To(ConsistOf(id("Mine")))
		Expect(t.children("")).To(Equal([]string{id("Mine")}))
		Expect(t.children(id("Mine"))).To(Equal([]string{id("Mine / Dead rows")}))
		Expect(t.search("bloat")).To(ConsistOf(id("Mine"), id("Mine / Deeper")))
		Expect(t.search("nothing like this")).To(BeEmpty())
		Expect(t.children("")).To(BeEmpty())
		Expect(t.search("")).To(BeNil())
		Expect(t.children("")).To(HaveLen(2))
		Expect(names(t.chosen())).To(Equal([]string{"Blocked sessions"}), "ticks stay")
	})

	It("leaves out the built-in branch when there is none, and says what was added", func() {
		Expect(newPickTree(nil, querylib.Empty(), nil).children("")).To(BeEmpty())
		Expect(addedText(3, 0, "Chapter 1")).To(Equal("Added 3 queries to Chapter 1"))
		Expect(addedText(1, 2, "Vacuum")).To(Equal("Added 1 query to Vacuum · skipped 2 queries that need a master row"))
	})
})
