package params

import (
	"strings"
	"testing"
)

var row = Row{
	Columns: []string{"oid", "usename", "schemaname", "tablename", "note", "Mixed"},
	Values:  []string{"16384", "robert", "Sales", `Order "items"`, "", "x"},
	Nulls:   []bool{false, false, false, false, true, false},
}

func TestFill(t *testing.T) {
	cases := []struct{ in, want string }{
		{"select * from pg_tables where tableowner = {usename}",
			"select * from pg_tables where tableowner = 'robert'"},
		{"select relname from pg_class where relowner = {oid}",
			"select relname from pg_class where relowner = '16384'"},
		{"select count(*) from {schemaname:ident}.{tablename:ident}",
			`select count(*) from "Sales"."Order ""items"""`},
		{"select {note} is null", "select NULL is null"},
		{"select {MIXED}, {mixed}", "select 'x', 'x'"},
		// left alone: literals, quoted identifiers, comments, dollar quotes, non-names
		{"select '{usename}', \"{usename}\" -- {usename}\n, {usename}",
			"select '{usename}', \"{usename}\" -- {usename}\n, 'robert'"},
		{"select /* {oid} /* nested {oid} */ */ {oid}", "select /* {oid} /* nested {oid} */ */ '16384'"},
		{"select $$ {oid} $$, $q$ {oid} $q$, {oid}", "select $$ {oid} $$, $q$ {oid} $q$, '16384'"},
		{"select '{1,2}'::int[], array[1] @> '{1}', { oid }", "select '{1,2}'::int[], array[1] @> '{1}', { oid }"},
		{"select e'it\\'s {oid}', {oid}", "select e'it\\'s {oid}', '16384'"},
	}
	for _, c := range cases {
		got, err := Fill(c.in, row)
		if err != nil || got != c.want {
			t.Errorf("Fill(%q)\n got  %q (%v)\n want %q", c.in, got, err, c.want)
		}
	}
}

func TestFillInjectionIsQuoted(t *testing.T) {
	evil := Row{Columns: []string{"v"}, Values: []string{"x'; drop table t; --"}}
	got, err := Fill("select * from t where c = {v}", evil)
	if err != nil || got != "select * from t where c = 'x''; drop table t; --'" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestFillErrors(t *testing.T) {
	for _, in := range []string{"select {nope}", "select {note:ident}", "select {oid:raw}"} {
		if _, err := Fill(in, row); err == nil {
			t.Errorf("Fill(%q) should fail", in)
		}
	}
	_, err := Fill("select {nope}", row)
	if !strings.Contains(err.Error(), "usename") {
		t.Errorf("error should list the columns: %v", err)
	}
}

func TestTextAndNames(t *testing.T) {
	if got := Text("Tables of {usename} ({oid}), {note}, {unknown}", row); got != "Tables of robert (16384), NULL, {unknown}" {
		t.Fatalf("Text: %q", got)
	}
	if got := strings.Join(Names("select {a}, {b:ident}, '{c}', {a}"), ","); got != "a,b" {
		t.Fatalf("Names: %q", got)
	}
}
