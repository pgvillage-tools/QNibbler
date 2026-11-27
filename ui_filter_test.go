package main

import (
	"testing"

	"QNibbler/internal/resultset"
)

func TestFilterCond(t *testing.T) {
	r := &resultset.Result{Columns: []string{"state", "pid"}}
	s := func(v string) *string { return &v }
	r.AddRow([]*string{s("active"), s("1")})
	r.AddRow([]*string{s("idle"), s("2")})
	r.AddRow([]*string{nil, s("3")})
	count := func(c filterCond) (n int) {
		for i := range r.Rows {
			if c.match(r, i) {
				n++
			}
		}
		return
	}
	only := filterCond{col: 0, name: "state", value: "active"}
	hide := filterCond{col: 0, name: "state", value: "active", exclude: true}
	null := filterCond{col: 0, name: "state", null: true}
	notNull := filterCond{col: 0, name: "state", null: true, exclude: true}
	if count(only) != 1 || count(hide) != 2 || count(null) != 1 || count(notNull) != 2 {
		t.Errorf("counts %d %d %d %d", count(only), count(hide), count(null), count(notNull))
	}
	if c := (filterCond{col: 0, name: "state", value: "active", off: true}); c.label() != "state = active" {
		t.Errorf("label of a switched-off condition: %q", c.label())
	}
	for c, want := range map[filterCond]string{only: "state = active", hide: "state ≠ active", null: "state is NULL", notNull: "state is not NULL"} {
		if c.label() != want {
			t.Errorf("label %q, want %q", c.label(), want)
		}
	}
}

func TestCondsMatcherOrWithinColumn(t *testing.T) {
	r := &resultset.Result{Columns: []string{"type", "auth_method"}}
	s := func(v string) *string { return &v }
	for _, row := range [][2]string{{"local", "peer"}, {"host", "scram"}, {"local", "trust"}, {"host", "trust"}} {
		r.AddRow([]*string{s(row[0]), s(row[1])})
	}
	count := func(conds ...filterCond) (n int) {
		keep := condsMatcher(conds)
		for i := range r.Rows {
			if keep(r, i) {
				n++
			}
		}
		return
	}
	trust := filterCond{col: 1, name: "auth_method", value: "trust"}
	peer := filterCond{col: 1, name: "auth_method", value: "peer"}
	local := filterCond{col: 0, name: "type", value: "local"}
	if n := count(trust, peer); n != 3 {
		t.Errorf("trust or peer: %d rows, want 3", n)
	}
	if n := count(trust, peer, local); n != 2 {
		t.Errorf("(trust or peer) and local: %d rows, want 2", n)
	}
	if n := count(); n != 4 {
		t.Errorf("no conditions: %d rows, want 4", n)
	}
}
