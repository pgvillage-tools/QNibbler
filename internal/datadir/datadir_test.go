package datadir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedDirPerSystem(t *testing.T) {
	cases := map[string]string{
		"darwin":  "/Users/Shared/QNibbler",
		"linux":   "/var/lib/qnibbler",
		"freebsd": "/var/lib/qnibbler",
	}
	for goos, want := range cases {
		if got := sharedDir(goos, ""); got != want {
			t.Errorf("%s: %s, want %s", goos, got, want)
		}
	}
	if got := sharedDir("windows", "D:\\PD"); !strings.HasSuffix(got, "QNibbler") || !strings.HasPrefix(got, "D:\\PD") {
		t.Errorf("windows: %s", got)
	}
}

func TestFindOrder(t *testing.T) {
	base := t.TempDir()
	wd := filepath.Join(base, "work")
	shared := filepath.Join(base, "shared", "qnibbler")
	home := filepath.Join(base, "home")
	os.MkdirAll(wd, 0o755)
	os.MkdirAll(home, 0o755)

	// 2. shared folder, created when missing
	i := find(wd, shared, home, "linux")
	if !i.Shared || i.Dir != shared || i.Warning != "" || i.FilePerm() != 0o664 {
		t.Fatalf("shared: %+v", i)
	}
	if fi, err := os.Stat(shared); err != nil || !fi.IsDir() {
		t.Fatal("shared folder not created")
	}

	// 1. a start folder with queries.json wins
	os.WriteFile(filepath.Join(wd, QueriesFile), []byte("[]"), 0o644)
	if i := find(wd, shared, home, "linux"); i.Dir != wd || i.Shared {
		t.Fatalf("start folder: %+v", i)
	}

	// 3. shared folder not writable (here: a file where the folder should be) -> home, with a warning
	blocked := filepath.Join(base, "blocked")
	os.WriteFile(blocked, []byte("x"), 0o644)
	i = find(filepath.Join(base, "elsewhere"), filepath.Join(blocked, "qnibbler"), home, "linux")
	if i.Shared || i.Dir != filepath.Join(home, "QNibbler") || !strings.Contains(i.Warning, "sudo ./install.sh") || i.FilePerm() != 0o644 {
		t.Fatalf("fallback: %+v", i)
	}
}

func TestCopyAndSamePath(t *testing.T) {
	dir := t.TempDir()
	i := Info{Dir: dir, Shared: true}
	src := filepath.Join(t.TempDir(), "mine.json")
	os.WriteFile(src, []byte(`[{"name":"x","sql":"select 1"}]`), 0o600)
	if err := i.Copy(src, i.QueryFile()); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(i.QueryFile()); fi == nil || fi.Size() == 0 {
		t.Fatal("not copied")
	}
	if err := i.Copy(src, i.QueryFile()); err == nil {
		t.Fatal("existing file overwritten")
	}
	if !SamePath(i.QueryFile(), filepath.Join(dir, ".", QueriesFile)) || SamePath(src, i.QueryFile()) || SamePath("", "") {
		t.Fatal("SamePath")
	}
}

func TestMigrateFromQNibble(t *testing.T) {
	oldDir := t.TempDir()
	newDir := t.TempDir()
	os.WriteFile(filepath.Join(oldDir, QueriesFile), []byte(`[{"name":"mine","sql":"select 1"}]`), 0o644)
	i := Info{Dir: newDir, Shared: true}
	msg := i.migrate(oldDir)
	if !strings.Contains(msg, QueriesFile) || strings.Contains(msg, ChecksFile) {
		t.Fatalf("migrate: %q", msg)
	}
	data, _ := os.ReadFile(i.QueryFile())
	if !strings.Contains(string(data), "mine") {
		t.Fatal("not copied")
	}
	if _, err := os.Stat(filepath.Join(oldDir, QueriesFile)); err != nil {
		t.Fatal("old file must stay")
	}
	// a second start copies nothing (the new file exists)
	os.WriteFile(i.QueryFile(), []byte(`[]`), 0o644)
	if msg := i.migrate(oldDir); msg != "" {
		t.Fatalf("copied again: %q", msg)
	}
	if data, _ := os.ReadFile(i.QueryFile()); string(data) != "[]" {
		t.Fatal("new file overwritten")
	}
	if i.migrate(newDir) != "" {
		t.Fatal("same folder")
	}
}

func TestLegacySharedNames(t *testing.T) {
	if sharedDirNamed("darwin", "", legacyName, legacyNameLower) != "/Users/Shared/QNibble" ||
		sharedDirNamed("linux", "", legacyName, legacyNameLower) != "/var/lib/qnibble" {
		t.Fatal("legacy names")
	}
}
