package main

import (
	"strings"
	"testing"

	"QNibbler/internal/resultset"
)

func TestPidColumn(t *testing.T) {
	cases := map[string]int{
		"pid,usename":                0,
		"usename,PID":                1,
		"blocked_pid,blocked_by":     0,
		"blocked_pid,pid":            1, // pid wins over blocked_pid
		"datname,sessions":           -1,
		"application_pid_note,state": -1,
	}
	for cols, want := range cases {
		r := &resultset.Result{Columns: strings.Split(cols, ",")}
		if got := pidColumn(r); got != want {
			t.Errorf("pidColumn(%s) = %d, want %d", cols, got, want)
		}
	}
	if pidColumn(nil) != -1 {
		t.Error("nil result")
	}
}

func TestSessionDescribe(t *testing.T) {
	s := &sessionPick{pid: 4242, user: "app", db: "shop", state: "active", query: "select *\n  from orders"}
	got := s.describe()
	for _, want := range []string{"pid 4242", "user app", "database shop", "state active", "select * from orders"} {
		if !strings.Contains(got, want) {
			t.Errorf("describe misses %q:\n%s", want, got)
		}
	}
}
