package querylib

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The built-in library", func() {
	l := Starter()

	It("loads without warnings", func() {
		Expect(l.Warnings).To(BeEmpty())
		Expect(l.Count()).To(BeNumerically(">=", 25))
	})

	It("has only folders at the top, and no chart with the same label and value column", func() {
		for _, id := range l.ChildIDs("") {
			Expect(l.IsBranch(id)).To(BeTrue(), "root %q should be a folder", id)
			for _, cid := range l.ChildIDs(id) {
				n := l.Get(cid)
				if n.Graph() != "" && !n.WideHeat() { // a wide heatmap has no value column
					Expect(n.ValCol).NotTo(Equal(n.LabCol), "%s: label and value column are the same", l.Path(n))
				}
			}
		}
	})

	It("has the heatmap demo", func() {
		h := l.Find("QNibbler demo / Random week as a heatmap")
		Expect(h).NotTo(BeNil())
		Expect(h.Graph()).To(Equal("heatmap"))
		Expect(h.ColCol).To(Equal(1))
	})
})

var _ = Describe("A QNibble 1 query file", func() {
	// including duplicate names, a name with a slash, a query without SQL and an unknown chart
	var l *Library
	var kids []string
	BeforeEach(func() {
		var err error
		l, err = Parse([]byte(`[
		  {"name": "Main", "children": [
		    {"name": "Sizes", "sql": "select 1", "type": "q", "query_id": "Q1", "graph": "pie", "valcol": 1, "labelcol": 0},
		    {"name": "Sizes", "sql": "select 2"},
		    {"name": "a/b", "sql": "select pg_size_pretty(1)"},
		    {"name": "Empty"}
		  ]},
		  {"name": "Other", "children": [{"name": "Vacuum", "sql": "select * from pg_stat_user_tables", "graph": "donut"}]}
		]`), "test")
		Expect(err).NotTo(HaveOccurred())
		kids = l.ChildIDs("Main")
	})

	It("warns about the duplicate, the missing SQL and the unknown chart", func() {
		Expect(l.Warnings).To(HaveLen(3))
	})

	It("numbers a duplicate name and keeps a slash in a name", func() {
		Expect(kids).To(HaveLen(4))
		Expect(l.Get(kids[1]).Name).To(Equal("Sizes (2)"))
		Expect(l.Get(kids[2]).Name).To(Equal("a/b"))
		Expect(l.Path(l.Get(kids[2]))).To(Equal("Main / a/b"))
	})

	It("keeps every field", func() {
		n := l.Get(kids[0])
		Expect(n.Graph()).To(Equal("pie"))
		Expect(n.ValCol).To(Equal(1))
		Expect(n.QueryID).To(BeNumerically(">=", 1000), "a QNibble 1 text id becomes a number")
	})

	It("gives nothing for an unknown folder", func() {
		Expect(l.ChildIDs("Nope")).To(BeNil())
	})
})

var _ = Describe("Parse", func() {
	It("says on which line the JSON is broken", func() {
		_, err := Parse([]byte("[\n {\"name\": \"x\",\n  \"sql\": }\n]"), "f.json")
		Expect(err).To(MatchError(ContainSubstring("line 3")))
	})

	It("takes a single folder instead of a list", func() {
		l, err := Parse([]byte(`{"name":"Root","children":[{"name":"q","sql":"select 1"}]}`), "x")
		Expect(err).NotTo(HaveOccurred())
		Expect(l.Roots).To(HaveLen(1))
		Expect(l.Count()).To(Equal(1))
	})
})

var _ = Describe("Finding a query", func() {
	l := Starter()

	It("finds it by its path, with or without spaces around the parts", func() {
		n := l.Find("Activity / Idle in transaction")
		Expect(n).NotTo(BeNil())
		Expect(n.Name).To(Equal("Idle in transaction"))
		Expect(n.IsFolder()).To(BeFalse())
		Expect(l.Find(" Activity/Idle in transaction ")).To(BeIdenticalTo(n))
	})

	It("gives nil for an unknown path", func() {
		Expect(l.Find("Activity / nope")).To(BeNil())
		Expect(l.Find("")).To(BeNil())
	})

	It("locates it by name when the folder differs, in any case", func() {
		n := l.Locate("Somewhere else / idle IN transaction")
		Expect(n).NotTo(BeNil())
		Expect(n.Name).To(Equal("Idle in transaction"))
	})

	It("does not locate a folder or an unknown name", func() {
		Expect(l.Locate("Activity")).To(BeNil())
		Expect(l.Locate("Nowhere / nothing")).To(BeNil())
	})
})

var _ = Describe("A heatmap query in the file", func() {
	It("keeps its chart, its columns and its colour", func() {
		n := &Node{Name: "h", SQL: "select 1", GraphType: "heatmap", LabCol: 0, ColCol: 1, ValCol: 2, Color: "green"}
		b, err := n.MarshalJSON()
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(ContainSubstring(`"colcol":1`))
		var back Node
		Expect(json.Unmarshal(b, &back)).To(Succeed())
		Expect(back.Graph()).To(Equal("heatmap"))
		Expect(back.ColCol).To(Equal(1))
		Expect(back.ValCol).To(Equal(2))
		Expect(back.Color).To(Equal("green"))
	})
})
