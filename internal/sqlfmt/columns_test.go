package sqlfmt

import (
	"reflect"
	"testing"
)

func TestSelectColumns(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"SELECT application_name, COUNT(*) AS active_sessions FROM pg_stat_activity", []string{"application_name", "active_sessions"}},
		{"select a.x, b.\"Y\", count(*) n, sum(z)::int, now() - t AS age, 1+2, case when a then 1 end, x::text from t",
			[]string{"x", "Y", "n", "sum", "age", "?column?", "case", "x"}},
		{"with q as (select 1 as a) select distinct on (b) b, c as \"My Col\" from q order by 1", []string{"b", "My Col"}},
		{"select left(query, 10), coalesce(a, b) from t", []string{"left", "coalesce"}},
		{"select * from t", nil},
		{"select t.* from t", nil},
		{"update t set a = 1", nil},
		{"select (select max(x) from y) as m, a -- note\n, b from t", []string{"m", "a", "b"}},
	}
	for _, c := range cases {
		got, ok := SelectColumns(c.sql)
		if !reflect.DeepEqual(got, c.want) || ok != (c.want != nil) {
			t.Errorf("%s\n got %q %v, want %q", c.sql, got, ok, c.want)
		}
	}
}

func TestHasParams(t *testing.T) {
	for sql, want := range map[string]bool{
		"select * from t where id = $1":    true,
		"select '$1' from t -- $2":         false,
		"select $$ $1 $$, {col} from t":    false,
		"update t set a = $2 where b = $1": true,
		"select price from t where p > 1":  false,
	} {
		if got := HasParams(sql); got != want {
			t.Errorf("%q: %v", sql, got)
		}
	}
}
