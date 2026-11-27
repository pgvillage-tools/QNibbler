package pg

import "testing"

func TestCellText(t *testing.T) {
	cases := []struct {
		oid  uint32
		in   string
		want string
	}{
		{oidBool, "t", "true"},
		{oidBool, "f", "false"},
		{oidBoolArray, "{t,f,NULL,t}", "{true,false,NULL,true}"},
		{oidBoolArray, "{}", "{}"},
		{25, "t", "t"}, // text stays as it is
		{23, "42", "42"},
		{1009, "{f,t}", "{f,t}"}, // text[]: not booleans
	}
	for _, c := range cases {
		if got := cellText(c.oid, []byte(c.in)); got != c.want {
			t.Errorf("cellText(%d, %q) = %q, want %q", c.oid, c.in, got, c.want)
		}
	}
}

func TestDSNQuotes(t *testing.T) {
	p := Params{Host: "db", User: "rob", Password: `it's a "pw" \x`, Database: "app", SSLMode: "prefer"}
	want := `host='db' user='rob' password='it\'s a "pw" \\x' dbname='app' sslmode='prefer' application_name='QNibbler' connect_timeout='15'`
	if got := p.DSN(); got != want {
		t.Fatalf("DSN:\n%s\nwant\n%s", got, want)
	}
	if r := p.Redacted(); r == p.DSN() || !contains(r, "password=********") {
		t.Fatalf("redacted: %s", r)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
