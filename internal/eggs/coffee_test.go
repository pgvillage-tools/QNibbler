package eggs

import (
	"testing"
	"time"
)

func TestIsCoffee(t *testing.T) {
	yes := []string{
		"select * from pg_stat_coffee",
		"SELECT * FROM PG_STAT_COFFEE;",
		"  select *\n  from pg_catalog.pg_stat_coffee ; ",
		"-- break\nselect count(*) from pg_stat_coffee",
		"select beverage, cups from pg_stat_coffee",
		"table pg_stat_coffee",
		"TABLE pg_catalog.pg_stat_coffee;",
	}
	no := []string{
		"select * from pg_stat_activity",
		"select * from pg_stat_coffee where cups > 2",
		"select 'pg_stat_coffee'",
		"select * from pg_stat_coffee; select 1",
		"drop table pg_stat_coffee",
		"select * from my_pg_stat_coffee",
		"",
	}
	for _, s := range yes {
		if !IsCoffee(s) {
			t.Errorf("not recognised: %q", s)
		}
	}
	for _, s := range no {
		if IsCoffee(s) {
			t.Errorf("wrongly recognised: %q", s)
		}
	}
}

func TestCoffee(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 50, 0, 0, time.UTC)
	r := Coffee(now, 23)
	if len(r.Rows) != 6 || r.Cell(0, 1) != "7" || r.Cell(0, 4) != "10:38" || !r.IsNull(5, 2) {
		t.Fatalf("rows: %v", r.Rows)
	}
	if r.Cell(3, 3) != "brewing" {
		t.Fatal("the double espresso should be brewing")
	}
	labels, values, err := r.Series(0, 1)
	if err != nil || len(labels) != 6 || values[5] != 0 {
		t.Fatalf("chart series: %v %v %v", labels, values, err)
	}
}
