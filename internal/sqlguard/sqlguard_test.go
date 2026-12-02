package sqlguard

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Classify", func() {
	DescribeTable("sees no SQL in",
		func(sql string) { Expect(Classify(sql)).To(Equal(Empty)) },
		Entry("nothing", ""),
		Entry("comments only", "  -- only a comment\n /* and another */ "),
	)

	DescribeTable("lets read-only connections run",
		func(sql string) { Expect(Classify(sql)).To(Equal(Read)) },
		Entry(nil, "select 1"),
		Entry(nil, "SELECT * FROM t;"),
		Entry(nil, "with x as (select 1) select * from x"),
		Entry(nil, "show work_mem"),
		Entry(nil, "explain select * from t"),
		Entry(nil, "values (1),(2)"),
		Entry(nil, "table pg_class"),
		Entry("a write in a literal", "select 'drop table x; delete from y'"),
		Entry("a keyword as a quoted name", "select \"update\" from t"),
		Entry("a write in a dollar quote", "select $$ insert into x $$"),
		Entry("a write in a tagged dollar quote", "select $body$ delete $body$ as x"),
		Entry("a write in a line comment", "select 1 -- ; delete from t"),
		Entry("a write in a block comment", "select 1 /* ; delete from t */"),
		Entry("a backslash at the end of a literal", "select 'C:\\' as path"),
		Entry("two reads", "select 1; select 2"),
		Entry("a comment before the SELECT", "  /* lead */ select now()"),
	)

	DescribeTable("sees a write in",
		func(sql string) { Expect(Classify(sql)).To(Equal(Write)) },
		Entry(nil, "update t set a = 1"),
		Entry(nil, "delete from t"),
		Entry(nil, "insert into t values (1)"),
		Entry(nil, "drop table t"),
		Entry(nil, "truncate t"),
		Entry(nil, "vacuum full t"),
		Entry("a SET that undoes read-only", "set default_transaction_read_only = off"),
		Entry("BEGIN", "begin"),
		Entry("a write after a read", "select 1; delete from t"),
		Entry("a write in a WITH", "with d as (delete from t returning *) select * from d"),
		Entry("EXPLAIN ANALYZE of a write", "explain analyze delete from t"),
		Entry("SELECT INTO", "select * into newtab from t"),
		Entry("terminating a session", "select pg_terminate_backend(123)"),
		Entry("cancelling a query, in capitals", "SELECT PG_CANCEL_BACKEND(pid) from pg_stat_activity"),
		Entry("nextval", "select nextval('s')"),
		Entry("FOR UPDATE", "select * from t for update"),
		Entry("a write after an escape string", "select e'it\\'s' ; delete from t"),
	)
})

var _ = Describe("Statements", func() {
	It("counts statements, not semicolons in literals or comments", func() {
		Expect(Statements("select 1; select ';'; -- x;\n select 3;")).To(Equal(3))
	})

	It("knows a single read", func() {
		Expect(IsSingleRead("select 1;")).To(BeTrue())
		Expect(IsSingleRead("select 1; select 2")).To(BeFalse())
		Expect(IsSingleRead("update t set a=1")).To(BeFalse())
	})

	It("trims the semicolons at the end", func() {
		Expect(TrimTrailingSemicolons(" select 1 ;; \n")).To(Equal("select 1"))
	})
})
