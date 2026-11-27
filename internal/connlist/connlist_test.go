package connlist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPutFindDeleteAndFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "connections.json")
	l, err := Load(p, 0o664)
	if err != nil || len(l.Conns) != 0 {
		t.Fatalf("missing file: %v", err)
	}
	if err := l.Put(Conn{Name: "  "}); err == nil {
		t.Fatal("empty name accepted")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(l.Put(Conn{Name: "test", Host: "10.0.0.3", Database: "app", User: "rob", Color: "green"}))
	must(l.Put(Conn{Name: "Prod", Host: "DB1.example", Port: "5432", Database: "app", User: "rob", Color: "red", Production: true}))
	must(l.Put(Conn{Name: "acc", Host: "db2", Color: "none"}))
	if got := strings.Join(l.Names(), ","); got != "acc,Prod,test" {
		t.Fatalf("sorted names: %s", got)
	}
	// same place: host case and the default port do not matter
	if c, ok := l.Find(Conn{Host: "db1.example", Database: "app", User: "rob"}); !ok || c.Name != "Prod" || !c.Production {
		t.Fatalf("Find: %+v %v", c, ok)
	}
	if _, ok := l.Find(Conn{Host: "db1.example", Database: "app", User: "someone"}); ok {
		t.Fatal("other user matched")
	}
	// replace by name, case-insensitive
	must(l.Put(Conn{Name: "PROD", Host: "db1.example", Database: "app", User: "rob", Color: "purple", Production: true}))
	if len(l.Conns) != 3 {
		t.Fatalf("replace added: %d", len(l.Conns))
	}
	if c, _ := l.Get("prod"); c.Color != "purple" {
		t.Fatalf("replace: %+v", c)
	}
	if c, _ := l.Get("acc"); c.Color != "" {
		t.Fatal("none must be stored as empty")
	}
	if rgb, ok := (Conn{Color: "Red"}).RGB(); !ok || rgb.R != 0xd6 {
		t.Fatal("RGB red")
	}
	if _, ok := (Conn{}).RGB(); ok {
		t.Fatal("no colour")
	}
	must(l.Delete("Test"))

	// the file: no password field, rights as asked, loads back
	data, _ := os.ReadFile(p)
	if strings.Contains(strings.ToLower(string(data)), "password") {
		t.Fatal("password in the file")
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o664 {
		t.Fatalf("perm %v", fi.Mode().Perm())
	}
	l2, err := Load(p, 0o664)
	if err != nil || strings.Join(l2.Names(), ",") != "acc,PROD" {
		t.Fatalf("reload: %v %v", l2.Names(), err)
	}
	os.WriteFile(p, []byte("{broken"), 0o644)
	if _, err := Load(p, 0o664); err == nil {
		t.Fatal("broken file accepted")
	}
}
