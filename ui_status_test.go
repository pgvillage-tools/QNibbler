package main

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/querylib"
	"QNibbler/internal/resultset"
	"QNibbler/internal/status"
)

func fp(v float64) *float64 { return &v }

var _ = Describe("The status rule in the edit dialog", func() {
	DescribeTable("reads a rule into its terms and builds it back the same",
		func(r *status.Rule, mode, column, warn, crit string) {
			m, c, w, cr, ok := ruleMode(r)
			Expect(ok).To(BeTrue())
			Expect([]string{m, c, w, cr}).To(Equal([]string{mode, column, warn, crit}))
			back, err := buildRule(m, c, w, cr, r.Message)
			Expect(err).NotTo(HaveOccurred())
			Expect(back).To(Equal(r))
		},
		Entry("below, with both levels", &status.Rule{Column: "cache_hit_pct", WarnBelow: fp(99), CritBelow: fp(90), Message: "advice"},
			modeBelow, "cache_hit_pct", "99", "90"),
		Entry("above, only critical", &status.Rule{Column: "pct_used", CritAbove: fp(90.5)}, modeAbove, "pct_used", "", "90.5"),
		Entry("a text value", &status.Rule{Column: "autovacuum", CritEquals: sp("off")}, modeEquals, "autovacuum", "", "off"),
		Entry("there are rows: warn", &status.Rule{WarnIfRows: true}, modeRows, "", "warn", ""),
		Entry("there are rows: critical", &status.Rule{CritIfRows: true}, modeRows, "", "", "critical"),
		Entry("more rows than", &status.Rule{WarnAboveRows: func() *int { n := 2; return &n }()}, modeMore, "", "2", ""),
	)

	It("shows no status for a query without one", func() {
		m, _, _, _, ok := ruleMode(nil)
		Expect(ok).To(BeTrue())
		Expect(m).To(Equal(modeNone))
		r, err := buildRule(modeNone, "x", "1", "2", "advice")
		Expect(err).NotTo(HaveOccurred())
		Expect(r).To(BeNil())
	})

	DescribeTable("keeps a rule it cannot show as it is",
		func(r *status.Rule) {
			m, _, _, _, ok := ruleMode(r)
			Expect(ok).To(BeFalse())
			Expect(m).To(Equal(modeCustom))
		},
		Entry("a column by position (old checks)", &status.Rule{Col: 2, WarnAbove: fp(1)}),
		Entry("above and below together", &status.Rule{Column: "x", WarnAbove: fp(1), CritBelow: fp(0)}),
	)

	DescribeTable("refuses",
		func(mode, column, warn, crit, want string) {
			_, err := buildRule(mode, column, warn, crit, "")
			Expect(err).To(MatchError(ContainSubstring(want)))
		},
		Entry("a value rule without a column", modeAbove, "", "1", "", "pick the column"),
		Entry("a value rule without values", modeBelow, "x", "", "", "warning value, a critical value"),
		Entry("a value that is no number", modeAbove, "x", "lots", "", `"lots" is not a number`),
		Entry("more rows than nothing", modeMore, "", "", "", "number of rows"),
		Entry("a warning above the critical value", modeAbove, "x", "5", "2", "must be lower than the critical value"),
		Entry("a warning equal to the critical value", modeAbove, "x", "2", "2", "must be lower"),
		Entry("a warning below the critical value for below", modeBelow, "x", "90", "99", "must be higher than the critical value"),
	)

	It("takes a decimal comma", func() {
		r, err := buildRule(modeAbove, "x", "1,5", "", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(*r.WarnAbove).To(BeNumerically("==", 1.5))
	})

	It("gives a choice per PostgreSQL version and reads it back", func() {
		Expect(versionChoice(0)).To(Equal(anyVersion))
		Expect(versionChoice(150000)).To(Equal("PostgreSQL 15"))
		Expect(versionNum("PostgreSQL 15")).To(Equal(150000))
		Expect(versionNum(anyVersion)).To(BeZero())
		Expect(versionChoices()).To(ContainElement("PostgreSQL 18"))
	})
})

var _ = Describe("The traffic light in the status bar", func() {
	var res *resultset.Result
	var q *querylib.Node
	BeforeEach(func() {
		res = &resultset.Result{Columns: []string{"database", "cache_hit_pct"}}
		res.AddRow([]*string{sp("app"), sp("85.1")})
		q = &querylib.Node{Name: "Cache hit ratio", SQL: "select 1",
			Status: &status.Rule{Column: "cache_hit_pct", WarnBelow: fp(99), CritBelow: fp(80), Message: "check shared_buffers"}}
	})

	It("shows a warning with the reason and the advice", func() {
		line, st, ok := statusLine(q, "select 1", res)
		Expect(ok).To(BeTrue())
		Expect(st).To(Equal(status.Warn))
		Expect(line).To(Equal("⚠ Warning: app: cache_hit_pct = 85.1 (below 99) — check shared_buffers"))
	})

	It("shows OK without advice", func() {
		res.Rows[0][1] = "99.9"
		line, st, _ := statusLine(q, "select 1", res)
		Expect(st).To(Equal(status.OK))
		Expect(line).To(Equal("✓ OK"))
	})

	It("shows nothing for a query without a status, for ad-hoc SQL, or when the SQL was changed", func() {
		_, _, ok := statusLine(&querylib.Node{SQL: "select 1"}, "select 1", res)
		Expect(ok).To(BeFalse())
		_, _, ok = statusLine(nil, "select 1", res)
		Expect(ok).To(BeFalse())
		_, _, ok = statusLine(q, "select 2", res)
		Expect(ok).To(BeFalse())
	})

	It("ignores a different layout of the same SQL", func() {
		q.SQL = "select a from t"
		_, _, ok := statusLine(q, "SELECT a\nFROM t", res)
		Expect(ok).To(BeTrue())
	})

	DescribeTable("sums up the Report settings in one line next to the button",
		func(r *status.Rule, minVersion int, see, want string) {
			Expect(reportSummary(r, minVersion, see)).To(Equal(want))
		},
		Entry("nothing set", nil, 0, "", "No status"),
		Entry("a rule", &status.Rule{Column: "pct_used", WarnAbove: fp(75), CritAbove: fp(90)}, 0, "",
			"Warning above 75, critical above 90 (pct_used)"),
		Entry("a rule, a version and look further", &status.Rule{WarnIfRows: true}, 130000, "Activity / Long running queries (> 1 minute)",
			"Warning when there are rows · from PostgreSQL 13 · look further: Activity / Long running queries (> 1 minute)"),
	)
})
