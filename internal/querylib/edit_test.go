package querylib

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const sample = `[
  {"name": "Main", "children": [
    {"name": "A", "sql": "select 1", "graph": "bar", "labelcol": 0, "valcol": 1, "query_id": "M-1", "type": "t"},
    {"name": "B", "sql": "select 2"}
  ]},
  {"name": "Other", "children": [{"name": "C", "sql": "select 3"}]}
]`

// load writes the sample to a temporary queries.json and loads it.
func load() (*Library, string) {
	p := filepath.Join(GinkgoT().TempDir(), "queries.json")
	Expect(os.WriteFile(p, []byte(sample), 0o644)).To(Succeed())
	l, err := Load(p)
	Expect(err).NotTo(HaveOccurred())
	return l, p
}

func names(nodes []*Node) []string {
	var s []string
	for _, n := range nodes {
		s = append(s, n.Name)
	}
	return s
}

var _ = Describe("Editing the query tree", func() {
	var l *Library
	var p string
	var main, other, a *Node
	BeforeEach(func() {
		l, p = load()
		main, other, a = l.Get("Main"), l.Get("Other"), l.Get("Main\x1fA")
	})

	It("adds a query after the selected one", func() {
		q := NewQuery("New", "select now()")
		Expect(l.Add(main, q, a)).To(Succeed())
		Expect(names(main.Children)).To(Equal([]string{"A", "New", "B"}))
		Expect(l.Get("Main\x1fNew")).To(BeIdenticalTo(q))
	})

	It("refuses a second query with the same name in a folder", func() {
		Expect(l.Add(main, NewQuery("B", "x"), nil)).NotTo(Succeed())
	})

	It("adds an empty folder at the top", func() {
		Expect(l.Add(nil, NewFolder("Empty"), nil)).To(Succeed())
		Expect(l.IsBranch("Empty")).To(BeTrue())
	})

	It("renames a query and moves it to another folder", func() {
		b := l.Get("Main\x1fB")
		Expect(l.Update(b, other, Node{Name: "B2", SQL: "select 22", GraphType: "pie", ValCol: 1})).To(Succeed())
		Expect(l.Get("Other\x1fB2")).To(BeIdenticalTo(b))
		Expect(names(main.Children)).To(Equal([]string{"A"}))
		Expect(l.Parent(b)).To(BeIdenticalTo(other))
	})

	It("refuses to move a folder into itself", func() {
		Expect(l.Update(main, main, Node{Name: "Main"})).NotTo(Succeed())
	})

	It("moves a query up, but not past the top", func() {
		b := l.Get("Main\x1fB")
		Expect(l.Move(b, -1)).To(BeTrue())
		Expect(names(main.Children)).To(Equal([]string{"B", "A"}))
		Expect(l.Move(b, -1)).To(BeFalse())
		Expect(CountQueries(main)).To(Equal(2))
	})

	It("keeps the internal number of a query when it is edited, renamed or moved", func() {
		id := a.QueryID
		Expect(id).To(BeNumerically(">=", 1000))
		Expect(l.Update(a, other, Node{Name: "A2", SQL: "select 11", Type: "t", GraphType: "bar", ValCol: 1})).To(Succeed())
		Expect(a.QueryID).To(Equal(id))
	})

	It("keeps the heatmap columns and the colour when a query is edited", func() {
		Expect(l.Update(a, main, Node{Name: "A", SQL: "select 1", GraphType: "heatmap", LabCol: 0, ColCol: 1, ValCol: 2, Color: "green"})).To(Succeed())
		Expect(a.ColCol).To(Equal(1))
		Expect(a.Color).To(Equal("green"))
	})

	It("deletes a folder with its queries", func() {
		l.Delete(other)
		Expect(l.Get("Other")).To(BeNil())
		Expect(l.Count()).To(Equal(2))
	})

	Context("saving", func() {
		BeforeEach(func() {
			Expect(l.Add(nil, NewFolder("Empty"), nil)).To(Succeed())
			Expect(l.Update(l.Get("Main\x1fB"), other, Node{Name: "B2", SQL: "select 22", GraphType: "pie", ValCol: 1})).To(Succeed())
			Expect(l.Save(false)).To(Succeed())
		})

		It("keeps the original file as a backup", func() {
			bak, err := os.ReadFile(p + ".bak")
			Expect(err).NotTo(HaveOccurred())
			Expect(string(bak)).To(Equal(sample))
		})

		It("reads back the folders, the empty one included", func() {
			l2, err := Load(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(names(l2.Roots)).To(Equal([]string{"Main", "Other", "Empty"}))
			Expect(l2.IsBranch("Empty")).To(BeTrue())
			Expect(l2.Get("Empty").Children).To(BeEmpty())
		})

		It("reads back every field of a query", func() {
			l2, _ := Load(p)
			n := l2.Get("Main\x1fA")
			Expect(n.QueryID).To(Equal(1000), "the QNibble 1 id became the first own number")
			Expect(n.Type).To(Equal("t"))
			Expect(n.Graph()).To(Equal("bar"))
			Expect(n.ValCol).To(Equal(1))
		})

		It("reads back the moved query", func() {
			l2, _ := Load(p)
			n := l2.Get("Other\x1fB2")
			Expect(n).NotTo(BeNil())
			Expect(n.SQL).To(Equal("select 22"))
			Expect(n.Graph()).To(Equal("pie"))
		})

		It("refuses to overwrite a change by someone else, unless forced", func() {
			time.Sleep(20 * time.Millisecond)
			future := time.Now().Add(time.Minute)
			Expect(os.Chtimes(p, future, future)).To(Succeed())
			Expect(l.Save(false)).To(MatchError(ErrChangedOnDisk))
			Expect(l.Save(true)).To(Succeed())
		})
	})
})

var _ = Describe("The built-in library", func() {
	It("cannot be edited, but can be saved as a file of your own", func() {
		l := Starter()
		Expect(l.Editable()).To(BeFalse())
		Expect(l.Save(false)).To(MatchError(ErrBuiltin))
		p := filepath.Join(GinkgoT().TempDir(), "mine.json")
		Expect(l.SaveAs(p)).To(Succeed())
		Expect(l.Editable()).To(BeTrue())
		Expect(l.Source).To(Equal(p))
		l2, err := Load(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(l2.Count()).To(Equal(Starter().Count()))
	})

	It("has no file that could change", func() {
		Expect(Starter().ChangedOnDisk()).To(BeFalse())
	})
})

var _ = Describe("A new library of your own", func() {
	It("starts empty, without a file, and is not the built-in library", func() {
		l := Empty()
		Expect(l.Count()).To(Equal(0))
		Expect(l.Roots).To(BeEmpty())
		Expect(l.Editable()).To(BeFalse())
		Expect(l.Source).To(Equal(NoFileSource))
		Expect(l.Source).NotTo(Equal(BuiltinSource))
	})

	It("saves a first folder as a file with only that folder: no built-in query is copied", func() {
		l := Empty()
		p := filepath.Join(GinkgoT().TempDir(), "queries.json")
		Expect(l.SaveAs(p)).To(Succeed())
		Expect(l.Editable()).To(BeTrue())
		Expect(l.Add(nil, NewFolder("Robert's Library"), nil)).To(Succeed())
		Expect(l.Save(false)).To(Succeed())

		back, err := Load(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(names(back.Roots)).To(Equal([]string{"Robert's Library"}))
		Expect(back.Count()).To(Equal(0))
	})

	It("numbers its first query from 1000, apart from the built-in numbers", func() {
		l := Empty()
		Expect(l.SaveAs(filepath.Join(GinkgoT().TempDir(), "queries.json"))).To(Succeed())
		q := NewQuery("KEEPALIVE", "select 1")
		Expect(l.Add(nil, q, nil)).To(Succeed())
		Expect(q.QueryID).To(Equal(1000))
	})
})

var _ = Describe("A description", func() {
	It("of only spaces, tabs or empty lines (a Tab typed in the field) is read as no description", func() {
		l, err := Parse([]byte(`[{"name": "F", "children": [
			{"name": "Keepalive", "sql": "select 1", "description": "\t\t"},
			{"name": "Two", "sql": "select 2", "description": "  Line one.\nLine two.\n\n "}]}]`), "test")
		Expect(err).NotTo(HaveOccurred())
		Expect(l.Find("F/Keepalive").Description).To(BeEmpty())
		Expect(l.Find("F/Two").Description).To(Equal("Line one.\nLine two."), "the line break inside stays")
		data, err := l.JSON()
		Expect(err).NotTo(HaveOccurred())
		Expect(string(data)).NotTo(ContainSubstring(`\t`))
	})
})

var _ = Describe("A heatmap in the wide form", func() {
	It("is kept in the file as heat_layout wide, and only for a heatmap", func() {
		l, err := Parse([]byte(`[{"name": "F", "children": [
			{"name": "Wide", "sql": "select 1", "graph": "heatmap", "heat_layout": "Wide", "labelcol": 0},
			{"name": "Long", "sql": "select 2", "graph": "heatmap", "labelcol": 0, "colcol": 1, "valcol": 2},
			{"name": "Bar", "sql": "select 3", "graph": "bar", "heat_layout": "wide"}]}]`), "test")
		Expect(err).NotTo(HaveOccurred())
		Expect(l.Find("F/Wide").WideHeat()).To(BeTrue())
		Expect(l.Find("F/Long").WideHeat()).To(BeFalse())
		Expect(l.Find("F/Bar").WideHeat()).To(BeFalse(), "only a heatmap has a layout")
		data, err := l.JSON()
		Expect(err).NotTo(HaveOccurred())
		Expect(strings.Count(string(data), `"heat_layout": "wide"`)).To(Equal(1))
	})

	It("is shown by the built-in demo Sessions per database and state", func() {
		n := Starter().Find("QNibbler demo/Sessions per database and state")
		Expect(n).NotTo(BeNil())
		Expect(n.WideHeat()).To(BeTrue())
		Expect(n.SQL).To(ContainSubstring("count(*) filter (where state = 'active') as active"))
	})

	It("is shown by the built-in demo Random week, one column per day, next to the long form", func() {
		w := Starter().Find("QNibbler demo/Random week, one column per day")
		Expect(w).NotTo(BeNil())
		Expect(w.WideHeat()).To(BeTrue())
		Expect(w.LabCol).To(Equal(0))
		long := Starter().Find("QNibbler demo/Random week as a heatmap")
		Expect(long.Graph()).To(Equal("heatmap"))
		Expect(long.WideHeat()).To(BeFalse())
	})
})

var _ = Describe("A change on disk", func() {
	It("is seen, and is gone again after an own save", func() {
		l, p := load()
		Expect(l.ChangedOnDisk()).To(BeFalse(), "a fresh load is not changed")
		later := time.Now().Add(time.Minute)
		Expect(os.Chtimes(p, later, later)).To(Succeed())
		Expect(l.ChangedOnDisk()).To(BeTrue())
		Expect(l.DiskModTime().IsZero()).To(BeFalse())
		Expect(l.Save(true)).To(Succeed())
		Expect(l.ChangedOnDisk()).To(BeFalse())
	})
})

var _ = Describe("A detail query", func() {
	var l *Library
	var p string
	BeforeEach(func() {
		l, p = load()
		a := l.Get("Main\x1fA")
		upd := *a
		upd.Detail = &Node{Name: "Rows of {x}", SQL: "select * from t where x = {x}"}
		Expect(l.Update(a, l.Parent(a), upd)).To(Succeed())
		Expect(a.HasDetail()).To(BeTrue())
		Expect(l.Save(false)).To(Succeed())
	})

	It("is written to the file", func() {
		data, err := os.ReadFile(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(data)).To(ContainSubstring(`"detail": {`))
	})

	It("is read back, but not as a node of the tree", func() {
		l2, err := Load(p)
		Expect(err).NotTo(HaveOccurred())
		d := l2.Get("Main\x1fA").Detail
		Expect(d).NotTo(BeNil())
		Expect(d.Name).To(Equal("Rows of {x}"))
		Expect(d.SQL).To(Equal("select * from t where x = {x}"))
		Expect(d.ID()).To(BeEmpty())
		Expect(l2.Get("Main\x1fA\x1fRows of {x}")).To(BeNil())
	})

	It("can be removed", func() {
		l2, _ := Load(p)
		upd := *l2.Get("Main\x1fA")
		upd.Detail = nil
		Expect(l2.Update(l2.Get("Main\x1fA"), l2.Get("Main"), upd)).To(Succeed())
		Expect(l2.Get("Main\x1fA").HasDetail()).To(BeFalse())
	})
})
