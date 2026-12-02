package main

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/resultset"
)

func sp(v string) *string { return &v }

// matching counts the rows of r that keep matches.
func matching(r *resultset.Result, keep func(*resultset.Result, int) bool) (n int) {
	for i := range r.Rows {
		if keep(r, i) {
			n++
		}
	}
	return
}

var _ = Describe("A filter condition", func() {
	r := &resultset.Result{Columns: []string{"state", "pid"}}
	r.AddRow([]*string{sp("active"), sp("1")})
	r.AddRow([]*string{sp("idle"), sp("2")})
	r.AddRow([]*string{nil, sp("3")})

	only := filterCond{col: 0, name: "state", value: "active"}
	hide := filterCond{col: 0, name: "state", value: "active", exclude: true}
	null := filterCond{col: 0, name: "state", null: true}
	notNull := filterCond{col: 0, name: "state", null: true, exclude: true}

	DescribeTable("keeps the right rows",
		func(c filterCond, want int) { Expect(matching(r, c.match)).To(Equal(want)) },
		Entry("only this value", only, 1),
		Entry("hide this value", hide, 2),
		Entry("only NULL", null, 1),
		Entry("hide NULL", notNull, 2),
	)

	DescribeTable("has a label",
		func(c filterCond, want string) { Expect(c.label()).To(Equal(want)) },
		Entry("only this value", only, "state = active"),
		Entry("hide this value", hide, "state ≠ active"),
		Entry("only NULL", null, "state is NULL"),
		Entry("hide NULL", notNull, "state is not NULL"),
		Entry("switched off", filterCond{col: 0, name: "state", value: "active", off: true}, "state = active"),
	)
})

var _ = Describe("Several filter conditions", func() {
	r := &resultset.Result{Columns: []string{"type", "auth_method"}}
	for _, row := range [][2]string{{"local", "peer"}, {"host", "scram"}, {"local", "trust"}, {"host", "trust"}} {
		r.AddRow([]*string{sp(row[0]), sp(row[1])})
	}
	trust := filterCond{col: 1, name: "auth_method", value: "trust"}
	peer := filterCond{col: 1, name: "auth_method", value: "peer"}
	local := filterCond{col: 0, name: "type", value: "local"}

	It("on one column keep a row that matches any of them", func() {
		Expect(matching(r, condsMatcher([]filterCond{trust, peer}))).To(Equal(3))
	})

	It("on different columns keep a row that matches all columns", func() {
		Expect(matching(r, condsMatcher([]filterCond{trust, peer, local}))).To(Equal(2))
	})

	It("keep every row when there are none", func() {
		Expect(matching(r, condsMatcher(nil))).To(Equal(4))
	})
})
