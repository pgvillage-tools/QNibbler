package querylib

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/status"
)

// numbers gives the internal numbers of a list of queries.
func numbers(l *Library) []int {
	var out []int
	for _, n := range l.queries() {
		out = append(out, n.QueryID)
	}
	return out
}

var _ = Describe("Internal query numbers", func() {
	Context("loading an own query file", func() {
		It("numbers a QNibble 1 list without numbers from 1000, in tree order", func() {
			l, err := Parse([]byte(`[{"name":"F","children":[{"name":"a","sql":"1"},{"name":"b","sql":"2"}]},{"name":"c","sql":"3"}]`), "x")
			Expect(err).NotTo(HaveOccurred())
			Expect(numbers(l)).To(Equal([]int{1000, 1001, 1002}))
			Expect(l.Renumbered()).To(Equal(3))
			Expect(l.NextID).To(Equal(1003))
			Expect(l.Warnings).To(BeEmpty(), "missing numbers are normal, no warning")
		})

		It("replaces QNibble 1 text ids, and takes a number written as text", func() {
			l, _ := Parse([]byte(`[{"name":"a","sql":"1","query_id":"M-1"},{"name":"b","sql":"2","query_id":"1005"}]`), "x")
			Expect(numbers(l)).To(Equal([]int{1006, 1005}))
		})

		It("gives a number below 1000 in an own file a new one", func() {
			l, _ := Parse([]byte(`[{"name":"a","sql":"1","query_id":12}]`), "x")
			Expect(numbers(l)).To(Equal([]int{1000}))
		})

		It("keeps the first of two equal numbers and warns about the second", func() {
			l, _ := Parse([]byte(`[{"name":"a","sql":"1","query_id":1000},{"name":"b","sql":"2","query_id":1000}]`), "x")
			Expect(numbers(l)).To(Equal([]int{1000, 1001}))
			Expect(l.Warnings).To(ConsistOf(ContainSubstring("same internal number")))
		})

		It("never hands out a number below next_id again", func() {
			l, _ := Parse([]byte(`{"next_id": 1010, "queries": [{"name":"a","sql":"1","query_id":1000},{"name":"b","sql":"2"}]}`), "x")
			Expect(numbers(l)).To(Equal([]int{1000, 1010}))
			Expect(l.NextID).To(Equal(1011))
		})

		It("still reads a single folder", func() {
			l, err := Parse([]byte(`{"name":"F","children":[{"name":"a","sql":"1"}]}`), "x")
			Expect(err).NotTo(HaveOccurred())
			Expect(numbers(l)).To(Equal([]int{1000}))
		})

		It("does not number folders or detail queries", func() {
			l, _ := Parse([]byte(`[{"name":"F","children":[{"name":"a","sql":"1","detail":{"name":"d","sql":"2"}}]}]`), "x")
			Expect(l.Get("F").QueryID).To(BeZero())
			Expect(l.Get("F\x1fa").Detail.QueryID).To(BeZero())
		})
	})

	Context("editing", func() {
		var l *Library
		var p string
		BeforeEach(func() {
			l, p = load() // Main: A 1000, B 1001; Other: C 1002
		})

		It("gives a new query the next number", func() {
			q := NewQuery("New", "select 4")
			Expect(l.Add(l.Get("Main"), q, nil)).To(Succeed())
			Expect(q.QueryID).To(Equal(1003))
		})

		It("gives a copy of an own query a number of its own", func() {
			cp := *l.Get("Main\x1fA")
			cp.Name = "A copy"
			Expect(l.Add(l.Get("Main"), &cp, nil)).To(Succeed())
			Expect(cp.QueryID).To(Equal(1003))
			Expect(l.Get("Main\x1fA").QueryID).To(Equal(1000), "the original keeps its number")
		})

		It("gives a copy of a built-in query a number from 1000", func() {
			b := *Starter().queries()[0]
			Expect(b.QueryID).To(BeNumerically("<", 1000))
			Expect(l.Add(nil, &b, nil)).To(Succeed())
			Expect(b.QueryID).To(Equal(1003))
		})

		It("never hands out the number of a deleted query again", func() {
			l.Delete(l.Get("Other\x1fC"))
			q := NewQuery("New", "select 4")
			Expect(l.Add(nil, q, nil)).To(Succeed())
			Expect(q.QueryID).To(Equal(1003))
		})

		It("writes the numbers and next_id, and reads them back unchanged", func() {
			l.Delete(l.Get("Other\x1fC"))
			Expect(l.Save(false)).To(Succeed())
			data, err := os.ReadFile(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).To(And(ContainSubstring(`"next_id": 1003`), ContainSubstring(`"query_id": 1001`)))
			l2, err := Load(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(numbers(l2)).To(Equal([]int{1000, 1001}))
			Expect(l2.Renumbered()).To(BeZero())
			Expect(l2.NextID).To(Equal(1003))
		})

		It("finds a query by its number", func() {
			Expect(l.ByNumber(1001).Name).To(Equal("B"))
			Expect(l.ByNumber(999)).To(BeNil())
			Expect(l.ByNumber(0)).To(BeNil())
		})
	})

	Context("the built-in library", func() {
		It("has a unique number from 1 to 999 for every query", func() {
			seen := map[int]bool{}
			for _, id := range numbers(Starter()) {
				Expect(id).To(And(BeNumerically(">=", 1), BeNumerically("<=", 999)))
				Expect(seen[id]).To(BeFalse(), "number %d twice", id)
				seen[id] = true
			}
		})

		It("carries its fixed numbers in the file: nothing is numbered when loading", func() {
			Expect(Starter().Renumbered()).To(BeZero())
		})

		It("has a status rule on 15 queries and a broader query for 9, all of them in the library", func() {
			l := Starter()
			rules, sees := 0, 0
			for _, n := range l.queries() {
				if n.Status != nil {
					rules++
					Expect(n.Status.IsEmpty()).To(BeFalse(), n.Name)
					Expect(n.Status.Col).To(BeZero(), "%s: the column by name, not by position", n.Name)
				}
				if n.See != 0 {
					sees++
					Expect(l.ByNumber(n.See)).NotTo(BeNil(), "%s: look further to %d", n.Name, n.See)
					Expect(n.See).NotTo(Equal(n.QueryID))
				}
			}
			Expect(rules).To(Equal(15))
			Expect(sees).To(Equal(9))
			Expect(l.Count()).To(Equal(55))
		})

		It("becomes a library of your own, numbered from 1000, when saved as a file", func() {
			l := Starter()
			Expect(l.SaveAs(filepath.Join(GinkgoT().TempDir(), "q.json"))).To(Succeed())
			ids := numbers(l)
			Expect(ids[0]).To(Equal(1000))
			Expect(ids[len(ids)-1]).To(Equal(1000 + len(ids) - 1))
		})
	})
})

var _ = Describe("The report fields of a query", func() {
	It("keeps the status rule, the minimum version and the broader query in the file", func() {
		l, p := load()
		a := l.Get("Main\x1fA")
		upd := *a
		w := 99.0
		upd.Status = &status.Rule{Column: "pct", WarnBelow: &w, Message: "too low"}
		upd.MinVersion = 150000
		upd.See = 1001
		Expect(l.Update(a, l.Get("Main"), upd)).To(Succeed())
		Expect(l.Save(false)).To(Succeed())
		data, _ := os.ReadFile(p)
		Expect(string(data)).To(ContainSubstring(`"column": "pct"`))
		l2, err := Load(p)
		Expect(err).NotTo(HaveOccurred())
		n := l2.Get("Main\x1fA")
		Expect(n.Status).NotTo(BeNil())
		Expect(n.Status.Column).To(Equal("pct"))
		Expect(*n.Status.WarnBelow).To(BeNumerically("==", 99))
		Expect(n.Status.Message).To(Equal("too low"))
		Expect(n.MinVersion).To(Equal(150000))
		Expect(n.See).To(Equal(1001))
	})

	It("writes nothing extra for a query without them", func() {
		b, err := (&Node{Name: "q", SQL: "select 1"}).MarshalJSON()
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).NotTo(Or(ContainSubstring("status"), ContainSubstring("min_version"), ContainSubstring("see")))
	})
})
