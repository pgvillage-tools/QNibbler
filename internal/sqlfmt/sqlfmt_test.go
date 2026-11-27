package sqlfmt

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// collectSQL walks any JSON and returns every "sql" string in it.
func collectSQL(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if s, ok := val.(string); ok && k == "sql" {
				*out = append(*out, s)
				continue
			}
			collectSQL(val, out)
		}
	case []any:
		for _, val := range x {
			collectSQL(val, out)
		}
	}
}

func shippedSQL(t *testing.T) []string {
	var all []string
	for _, f := range []string{"../querylib/starter.json", "../report/checks.json"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		collectSQL(v, &all)
	}
	if len(all) < 60 {
		t.Fatalf("only %d SQL texts found", len(all))
	}
	return all
}

func TestShippedQueriesFormat(t *testing.T) {
	for _, sql := range shippedSQL(t) {
		out, err := Format(sql)
		if err != nil {
			t.Errorf("%v\n%s", err, sql)
			continue
		}
		again, err := Format(out)
		if err != nil || again != out {
			t.Errorf("not idempotent:\n--- first\n%s\n--- second\n%s", out, again)
		}
		if strings.Contains(out, "  \n") || strings.HasSuffix(out, " ") {
			t.Errorf("trailing spaces:\n%s", out)
		}
	}
}

func TestLayout(t *testing.T) {
	in := "select a, b as bee, count(*) from t join u on u.id = t.id and u.x > 1 where a between 1 and 2 and b in (select x from y where z = 'a  b') group by a, b order by 1 desc limit 5"
	want := `SELECT a,
       b AS bee,
       count(*)
FROM t
JOIN u ON u.id = t.id
    AND u.x > 1
WHERE a BETWEEN 1 AND 2
    AND b IN (
        SELECT x
        FROM y
        WHERE z = 'a  b'
    )
GROUP BY a, b
ORDER BY 1 DESC
LIMIT 5`
	got, err := Format(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestKeepsLiteralsAndComments(t *testing.T) {
	in := "select 'select  from' , \"Mixed Case\" , $$ where  x $$, E'a\\'b', $1, -1, x::int -- note  here\nfrom t /* keep   this */ where n<>-2"
	got, err := Format(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"'select  from'", `"Mixed Case"`, "$$ where  x $$", `E'a\'b'`, "$1", "-1", "x::int", "-- note  here", "/* keep   this */", "<> -2"} {
		if !strings.Contains(got, s) {
			t.Errorf("lost %q in:\n%s", s, got)
		}
	}
	if !strings.Contains(got, "-- note  here\nFROM") {
		t.Errorf("line comment must end its line:\n%s", got)
	}
}

func TestFunctionsAndParens(t *testing.T) {
	in := "select left(query, 10), count(*) filter (where not granted), rows from t where s = {schemaname} and n = {table_name:ident}"
	want := `SELECT left(query, 10),
       count(*) FILTER (WHERE NOT granted),
       rows
FROM t
WHERE s = {schemaname}
    AND n = {table_name:ident}`
	got, err := Format(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCase(t *testing.T) {
	in := "select a, case when x then 'y' when z then 'w' else coalesce(case when q then 1 end, 0)::text end as c from t"
	want := `SELECT a,
       CASE
           WHEN x THEN 'y'
           WHEN z THEN 'w'
           ELSE COALESCE(CASE WHEN q THEN 1 END, 0)::text
       END AS c
FROM t`
	got, err := Format(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSame(t *testing.T) {
	cases := []struct {
		a, b string
		same bool
	}{
		{"select a from t", "SELECT a\nFROM   t", true},
		{"select a from t", "select b from t", false},
		{"select 'a'", "select 'A'", false},
		{`select "A"`, `select "a"`, false},
		{"select a from t", "select a from t where 1=1", false},
		{"select -- x\n1", "select 1 -- x", false},
	}
	for _, c := range cases {
		if Same(c.a, c.b) != c.same {
			t.Errorf("Same(%q, %q) = %v", c.a, c.b, !c.same)
		}
	}
}

func TestEdgeCases(t *testing.T) {
	for _, in := range []string{
		"", "   ", "select", "select (", "select )", "select 'unterminated", "select $tag$ open",
		"select a from t; select b from u;",
		"with x as (select 1) select * from x",
		"select case when a then 'x' else 'y' end from t",
		"select count(*) filter (where a) over (partition by b order by c) from t",
		"select * from t left outer join u using (id) cross join v natural join w",
		"select array[1,2], a[1], coalesce(a, b), cast(a as text), extract(epoch from now())",
		"select * from (values (1), (2)) v(x)",
		"explain analyze select 1",
		"select a from t union all select b from u order by 1",
		"select x from t where a = 1 or (b = 2 and c = 3)",
		"select /* c */ 1 -- end",
		"select * from t where a = {col} and b = {name:ident} and c = '{1,2}'",
	} {
		out, err := Format(in)
		if err != nil {
			t.Errorf("%q: %v\n%s", in, err, out)
		}
	}
}
