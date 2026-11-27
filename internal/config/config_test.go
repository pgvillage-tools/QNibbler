package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyFileAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	// a QNibble 1 file, as written by the Default Config button
	legacy := "{\n  \"development_settings\": true,\n  \"QueryFile\": \"/Users/robert/queries.json\",\n  \"DefaultReport\": \"/Users/robert/report.html\"\n}"
	if err := os.WriteFile(p, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.QueryFile != "/Users/robert/queries.json" || c.DefaultReport != "/Users/robert/report.html" {
		t.Fatalf("legacy keys lost: %+v", c)
	}
	if c.MaxRows != DefaultMaxRows || c.LastConnection.SSLMode != "prefer" || !c.AutoRunEnabled() {
		t.Fatalf("defaults not applied: %+v", c)
	}
	c.SetAutoRun(false)
	c.LastConnection.Host = "db.example"
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if strings.Contains(string(data), "development_settings") || strings.Contains(strings.ToLower(string(data)), "password") {
		t.Fatalf("written file has legacy or secret keys:\n%s", data)
	}
	c2, err := Load(p)
	if err != nil || c2.AutoRunEnabled() || c2.LastConnection.Host != "db.example" {
		t.Fatalf("round trip: %+v %v", c2, err)
	}
}

func TestMissingAndBroken(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(filepath.Join(dir, "none.json"))
	if err != nil || c.MaxRows != DefaultMaxRows {
		t.Fatalf("missing file: %v", err)
	}
	p := filepath.Join(dir, "bad.json")
	os.WriteFile(p, []byte("{nope"), 0o644)
	if _, err := Load(p); err == nil {
		t.Fatal("broken file should give an error")
	}
}

func TestLegacySettingsCopiedOnce(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, LegacyAppName)
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "config.json"), []byte(`{"QueryFile":"/x/queries.json"}`), 0o600)
	p, err := pathIn(base)
	if err != nil || p != filepath.Join(base, AppName, "config.json") {
		t.Fatalf("path %s %v", p, err)
	}
	c, _ := Load(p)
	if c.QueryFile != "/x/queries.json" {
		t.Fatal("old settings not copied")
	}
	// the new file wins from then on
	c.QueryFile = "/y.json"
	Save(p, c)
	p, _ = pathIn(base)
	if c, _ := Load(p); c.QueryFile != "/y.json" {
		t.Fatal("old settings copied over new ones")
	}
}
