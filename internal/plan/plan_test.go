package plan

import (
	"fmt"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func load(name string) *Plan {
	b, err := os.ReadFile("testdata/" + name)
	Expect(err).NotTo(HaveOccurred())
	p, err := Parse(string(b))
	Expect(err).NotTo(HaveOccurred())
	return p
}

// texts are the texts of the findings, one per line.
func texts(p *Plan) string {
	all := ""
	for _, f := range p.Findings() {
		all += f.Text + "\n"
	}
	return all
}

// finding is the finding whose text contains part.
func finding(p *Plan, part string) Finding {
	for _, f := range p.Findings() {
		if strings.Contains(f.Text, part) {
			return f
		}
	}
	Fail(fmt.Sprintf("no finding with %q in:\n%s", part, texts(p)))
	return Finding{}
}

var _ = Describe("An estimated plan", func() {
	var p *Plan
	BeforeEach(func() { p = load("estimate.json") })

	It("is read as not executed, with a Sort on top", func() {
		Expect(p.Analyzed).To(BeFalse())
		Expect(p.Root.Type).To(Equal("Sort"))
		Expect(len(p.Rows())).To(BeNumerically(">=", 4))
		Expect(p.Summary()).To(ContainSubstring("not executed"))
	})

	It("gives shares that add up to about 1", func() {
		sum := 0.0
		for _, r := range p.Rows() {
			sum += r.Node.Share
		}
		Expect(sum).To(BeNumerically("~", 1, 0.05))
	})

	It("warns first about the big scan on orders", func() {
		fs := p.Findings()
		Expect(fs).NotTo(BeEmpty())
		Expect(fs[0].Warn).To(BeTrue())
	})
})

var _ = Describe("An analyzed plan", func() {
	// orders got 50,000 'odd' rows after ANALYZE: the estimate is far off,
	// and the seq scan throws most rows away
	var p *Plan
	BeforeEach(func() { p = load("analyze.json") })

	It("knows it was executed and how long it took", func() {
		Expect(p.Analyzed).To(BeTrue())
		Expect(p.Execution).To(BeNumerically(">", 0))
	})

	It("finds the wrong estimate and the wasteful scan", func() {
		Expect(texts(p)).To(And(ContainSubstring("estimated"), ContainSubstring("Seq Scan on orders reads")))
	})

	It("advises an index for the scan, with queries to look first", func() {
		scan := finding(p, "throws away")
		Expect(scan.Advice.Suggest).To(Equal("CREATE INDEX ON public.orders (status);"))
		Expect(scan.Advice.Looks).NotTo(BeEmpty())
		for _, l := range scan.Advice.Looks {
			Expect(l.SQL).To(ContainSubstring("'public.orders'::regclass"))
		}
	})

	It("advises ANALYZE for the wrong estimate", func() {
		Expect(finding(p, "estimated 1 rows").Advice.Suggest).To(Equal("ANALYZE public.orders;"))
	})
})

var _ = Describe("A plan with a nested loop", func() {
	It("advises an index on the filtered column", func() {
		s := finding(load("nested.json"), "throws away").Advice.Suggest
		Expect(s).To(BeElementOf("CREATE INDEX ON public.orders (amount);", "CREATE INDEX ON orders (amount);"))
	})
})

var _ = Describe("A plan with a sort on disk", func() {
	var p *Plan
	BeforeEach(func() { p = load("sortdisk.json") })

	It("finds the sort that spilled to disk", func() {
		Expect(texts(p)).To(ContainSubstring("spilled to disk"))
	})

	It("advises more work_mem for the session", func() {
		Expect(finding(p, "spilled").Advice.Suggest).To(HavePrefix("SET work_mem = '16MB'"))
	})

	It("shows the plan as text too", func() {
		Expect(p.Text()).To(ContainSubstring("Execution Time"))
	})
})

var _ = Describe("Parse", func() {
	DescribeTable("refuses what is no JSON plan",
		func(s string) {
			_, err := Parse(s)
			Expect(err).To(HaveOccurred())
		},
		Entry("empty", ""),
		Entry("an empty list", "[]"),
		Entry("a text plan", "QUERY PLAN"),
		Entry("JSON without a plan", `[{"x":1}]`),
	)
})

var _ = Describe("Advice", func() {
	It("gives no warning for a cheap scan of a catalog table", func() {
		p, err := Parse(`[{"Plan": {"Node Type": "Hash Join", "Total Cost": 61, "Plan Rows": 1, "Plans": [
		  {"Node Type": "Seq Scan", "Relation Name": "pg_class", "Schema": "pg_catalog", "Alias": "i",
		   "Total Cost": 43.3, "Plan Rows": 5, "Filter": "(pg_stat_get_numscans(i.oid) = 0)"}]}}]`)
		Expect(err).NotTo(HaveOccurred())
		for _, f := range p.Findings() {
			Expect(f.Warn).To(BeFalse(), "unexpected warning: %s", f.Text)
		}
	})

	It("finds the columns of a filter, also quoted ones and those without an alias", func() {
		n := &Node{Relation: "t", Alias: "x", Conditions: []string{
			`Filter: ((x.status = 'a'::text) AND (lower(x.name) ~~ 'b%'::text) AND (x."Big Col" > 5) AND (other.id = x.ref) AND (created IS NOT NULL))`}}
		Expect(n.filterColumns("Filter")).To(Equal([]string{"status", "Big Col", "ref", "created"}))
	})
})

// With DUMP=1 this prints the test plans as the Explain tab shows them, to
// look at by hand (ginkgo -v ./internal/plan).
var _ = Describe("Dump", func() {
	It("prints the test plans", func() {
		if os.Getenv("DUMP") == "" {
			Skip("set DUMP=1 to print the test plans")
		}
		for _, f := range []string{"estimate.json", "analyze.json", "sortdisk.json", "nested.json"} {
			p := load(f)
			fmt.Fprintf(GinkgoWriter, "=== %s: %s\n", f, p.Summary())
			for _, r := range p.Rows() {
				fmt.Fprintf(GinkgoWriter, "%s%-50s %5.1f%%  %s\n", strings.Repeat("  ", r.Depth), r.Node.Label(), r.Node.Share*100, r.Node.RowsText(p.Analyzed))
			}
			for _, x := range p.Findings() {
				fmt.Fprintf(GinkgoWriter, "  [warn=%v] %s\n", x.Warn, x.Text)
			}
		}
	})
})
