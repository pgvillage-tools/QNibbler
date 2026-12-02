package main

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/resultset"
)

var _ = Describe("The pid column of a result", func() {
	DescribeTable("is found",
		func(cols string, want int) {
			Expect(pidColumn(&resultset.Result{Columns: strings.Split(cols, ",")})).To(Equal(want))
		},
		Entry("first", "pid,usename", 0),
		Entry("in capitals", "usename,PID", 1),
		Entry("as blocked_pid", "blocked_pid,blocked_by", 0),
		Entry("pid wins over blocked_pid", "blocked_pid,pid", 1),
		Entry("not when there is none", "datname,sessions", -1),
		Entry("not inside another name", "application_pid_note,state", -1),
	)

	It("is not found without a result", func() {
		Expect(pidColumn(nil)).To(Equal(-1))
	})
})

var _ = Describe("The confirmation for Cancel and Terminate", func() {
	It("describes the session, with the query on one line", func() {
		s := &sessionPick{pid: 4242, user: "app", db: "shop", state: "active", query: "select *\n  from orders"}
		got := s.describe()
		for _, want := range []string{"pid 4242", "user app", "database shop", "state active", "select * from orders"} {
			Expect(got).To(ContainSubstring(want))
		}
	})
})
