package report

import (
	"time"

	g "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/querylib"
)

// a report file with two queries; the second looks further at the first
func importFile() *Bundle {
	lib, err := querylib.Parse([]byte(`{"next_id": 1003, "queries": [{"name": "Mine", "children": [
		{"name": "Table count", "query_id": 1001, "sql": "select 1", "status": {"warn_if_rows": true}},
		{"name": "Dead rows", "query_id": 1002, "sql": "select 2", "see": 1001, "graph": "heatmap", "heat_layout": "wide"}]}]}`), "test")
	Expect(err).NotTo(HaveOccurred())
	spec := &Spec{Title: "Weekly", Chapters: []*Chapter{
		{Title: "Tables", Queries: []*Entry{{Query: 1002, Title: "Dead rows here"}, {Query: 1001}}}}}
	b, _ := Export(spec, Libraries(lib, querylib.Starter()), "test", time.Now())
	data, err := mustBundle(b)
	Expect(err).NotTo(HaveOccurred())
	return data
}

// mustBundle reads the file back, as Import… does.
func mustBundle(b *Bundle) (*Bundle, error) {
	data := mustJSON(b)
	return ParseBundle(data)
}

var _ = g.Describe("Importing a report file", func() {
	var own *querylib.Library
	g.BeforeEach(func() {
		var err error
		// already a query of the same name and SQL: it is not linked to
		own, err = querylib.Parse([]byte(`{"next_id": 1001, "queries": [{"name": "Work", "children": [
			{"name": "Table count", "query_id": 1000, "sql": "select 1"}]}]}`), "own")
		Expect(err).NotTo(HaveOccurred())
	})

	g.It("copies every query into a new folder, with new numbers the report and look further point to", func() {
		im, err := importFile().Import(own, []string{"Health report", "Quick check"})
		Expect(err).NotTo(HaveOccurred())
		Expect(im.Queries).To(Equal(2))
		Expect(im.Folder.Name).To(Equal("Imported · Weekly"))
		Expect(own.Roots[len(own.Roots)-1]).To(BeIdenticalTo(im.Folder), "a new folder at the top, at the end")
		dead, count := im.Folder.Children[0], im.Folder.Children[1]
		Expect([]string{dead.Name, count.Name}).To(Equal([]string{"Dead rows", "Table count"}))
		Expect(count.QueryID).NotTo(Equal(1000), "copied, never linked to the query of the same name")
		Expect(own.ByNumber(count.QueryID)).To(BeIdenticalTo(count))
		Expect(dead.See).To(Equal(count.QueryID), "look further points to the copy")
		Expect(dead.WideHeat()).To(BeTrue())
		Expect(count.Status.WarnIfRows).To(BeTrue())

		Expect(im.Report.Title).To(Equal("Weekly"))
		es := im.Report.Chapters[0].Queries
		Expect([]int{es[0].Query, es[1].Query}).To(Equal([]int{dead.QueryID, count.QueryID}))
		Expect(es[0].Title).To(Equal("Dead rows here"))
		Expect(Build(im.Report, Libraries(own, querylib.Starter())).Groups[0].Checks[1].SQL).To(Equal("select 1"))
	})

	g.It("names the folder after the report's title here, also when imported again", func() {
		_, err := importFile().Import(own, nil)
		Expect(err).NotTo(HaveOccurred())
		im, err := importFile().Import(own, []string{"Weekly"})
		Expect(err).NotTo(HaveOccurred())
		Expect(im.Report.Title).To(Equal("Weekly (2)"))
		Expect(im.Folder.Name).To(Equal("Imported · Weekly (2)"))
		im, err = importFile().Import(own, []string{"Weekly", "Weekly (2)"})
		Expect(err).NotTo(HaveOccurred())
		Expect(im.Report.Title).To(Equal("Weekly (3)"))
		Expect(im.Folder.Name).To(Equal("Imported · Weekly (3)"), "the same as the report, not one behind")
		Expect(querylib.CountQueries(own.Roots[1]) + querylib.CountQueries(own.Roots[2]) + querylib.CountQueries(own.Roots[3])).To(Equal(6))
	})

	g.It("gives the folder its own free name when a folder of that name is left from before", func() {
		_, err := importFile().Import(own, nil) // folder Imported · Weekly; its report deleted later
		Expect(err).NotTo(HaveOccurred())
		im, err := importFile().Import(own, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(im.Report.Title).To(Equal("Weekly"))
		Expect(im.Folder.Name).To(Equal("Imported · Weekly (2)"))
	})

	g.It("keeps two queries of the same name apart", func() {
		b := importFile()
		b.Queries[1].Name = b.Queries[0].Name
		im, err := b.Import(own, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(im.Folder.Children[1].Name).To(Equal(im.Folder.Children[0].Name + " (2)"))
	})

	g.It("starts an empty library of your own", func() {
		lib := querylib.Empty()
		im, err := importFile().Import(lib, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(lib.Roots).To(HaveLen(1))
		for _, n := range im.Folder.Children {
			Expect(n.QueryID).To(BeNumerically(">=", 1000), "numbers of your own")
		}
	})

	g.It("refuses a file without queries, and changes nothing", func() {
		b := importFile()
		b.Queries = nil
		_, err := b.Import(own, nil)
		Expect(err).To(MatchError(ContainSubstring("nothing to import")))
		b = importFile()
		b.Report.Chapters[0].Queries[0].Query = 99
		_, err = b.Import(own, nil)
		Expect(err).To(MatchError(ContainSubstring("query 99")))
		Expect(own.Roots).To(HaveLen(1))
	})
})
