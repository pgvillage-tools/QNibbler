package sqlguard

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		sql  string
		want Kind
	}{
		{"", Empty},
		{"  -- only a comment\n /* and another */ ", Empty},
		{"select 1", Read},
		{"SELECT * FROM t;", Read},
		{"with x as (select 1) select * from x", Read},
		{"show work_mem", Read},
		{"explain select * from t", Read},
		{"values (1),(2)", Read},
		{"table pg_class", Read},
		{"select 'drop table x; delete from y'", Read},
		{"select \"update\" from t", Read},
		{"select $$ insert into x $$", Read},
		{"select $body$ delete $body$ as x", Read},
		{"select 1 -- ; delete from t", Read},
		{"select 1 /* ; delete from t */", Read},
		{"select 'C:\\' as path", Read},
		{"select 1; select 2", Read},
		{"update t set a = 1", Write},
		{"delete from t", Write},
		{"insert into t values (1)", Write},
		{"drop table t", Write},
		{"truncate t", Write},
		{"vacuum full t", Write},
		{"set default_transaction_read_only = off", Write},
		{"begin", Write},
		{"select 1; delete from t", Write},
		{"with d as (delete from t returning *) select * from d", Write},
		{"explain analyze delete from t", Write},
		{"select * into newtab from t", Write},
		{"select pg_terminate_backend(123)", Write},
		{"SELECT PG_CANCEL_BACKEND(pid) from pg_stat_activity", Write},
		{"select nextval('s')", Write},
		{"select * from t for update", Write},
		{"select e'it\\'s' ; delete from t", Write},
		{"  /* lead */ select now()", Read},
	}
	for _, c := range cases {
		if got := Classify(c.sql); got != c.want {
			t.Errorf("Classify(%q) = %v, want %v", c.sql, got, c.want)
		}
	}
}

func TestStatements(t *testing.T) {
	if n := Statements("select 1; select ';'; -- x;\n select 3;"); n != 3 {
		t.Fatalf("want 3 statements, got %d", n)
	}
	if !IsSingleRead("select 1;") || IsSingleRead("select 1; select 2") || IsSingleRead("update t set a=1") {
		t.Fatal("IsSingleRead wrong")
	}
	if got := TrimTrailingSemicolons(" select 1 ;; \n"); got != "select 1" {
		t.Fatalf("got %q", got)
	}
}
