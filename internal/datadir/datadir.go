// Package datadir finds QNibbler's data folder: the place of the query library
// (queries.json) and of your own reports (reports.json). It is one
// shared folder per computer, so every user of QNibbler works with the same
// queries (no passwords are stored there; each user keeps his own .pgpass and
// his own settings). In this order:
//
//  1. the folder the program is started from, when it already has a
//     queries.json (development, a USB stick);
//  2. the shared folder of the system: macOS /Users/Shared/QNibbler,
//     Windows C:\ProgramData\QNibbler, Linux /var/lib/qnibbler
//     (created by the program; on Linux by install.sh run with sudo);
//  3. when that folder cannot be used: QNibbler in the user's home folder,
//     with a warning.
//
// Write access for the users is the customer's responsibility (a group,
// ACLs): the program never changes the rights of existing files. In the shared
// folder it creates folders as 775 and files as 664, and (Linux, macOS) uses
// umask 002 for itself, so a login umask of 022 does not take the group-write
// away from its own new files. This is the same scheme as pgTestBuilder.
package datadir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Legacy names (QNibble, before 2.0.0): their data is copied once into the
// new data folder.
const (
	legacyName      = "QNibble"
	legacyNameLower = "qnibble"
)

// File names in the data folder.
const (
	QueriesFile = "queries.json"
	ReportsFile = "reports.json"
)

// Info is the data folder chosen for this session.
type Info struct {
	Dir      string
	Why      string // shown in the status bar and About
	Warning  string // "" = none
	Shared   bool
	Migrated string // files copied from the QNibble data folder, "" = none
}

// QueryFile is the shared query library.
func (i Info) QueryFile() string { return filepath.Join(i.Dir, QueriesFile) }

// ReportsFile is the shared report file (the reports of the Report builder).
func (i Info) ReportsFile() string { return filepath.Join(i.Dir, ReportsFile) }

// FilePerm and DirPerm: the rights new files and folders are created with
// (group-writable in the shared folder).
func (i Info) FilePerm() os.FileMode {
	if i.Shared {
		return 0o664
	}
	return 0o644
}

// SharedDir is the shared data folder of this system.
func SharedDir() string { return sharedDir(runtime.GOOS, os.Getenv("ProgramData")) }

func sharedDir(goos, programData string) string {
	return sharedDirNamed(goos, programData, "QNibbler", "qnibbler")
}

func sharedDirNamed(goos, programData, name, lower string) string {
	switch goos {
	case "darwin":
		return "/Users/Shared/" + name
	case "windows":
		if programData == "" {
			programData = `C:\ProgramData`
		}
		return filepath.Join(programData, name)
	}
	return "/var/lib/" + lower
}

// Find decides the data folder (see the package comment).
func Find() Info {
	wd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	i := find(wd, SharedDir(), home, runtime.GOOS)
	// QNibble (the name before 2.0.0) kept its data in a folder with the old name
	old := sharedDirNamed(runtime.GOOS, os.Getenv("ProgramData"), legacyName, legacyNameLower)
	if !i.Shared && home != "" {
		old = filepath.Join(home, legacyName)
	}
	i.Migrated = i.migrate(old)
	return i
}

// migrate copies queries.json from the old data folder when the new one does
// not have it yet. The old file stays. (QNibble also had report-checks.json;
// reports are built from the query library since 2.10.0, so it is not copied.)
func (i Info) migrate(oldDir string) string {
	if SamePath(oldDir, i.Dir) {
		return ""
	}
	var copied []string
	for _, name := range []string{QueriesFile} {
		from, to := filepath.Join(oldDir, name), filepath.Join(i.Dir, name)
		if exists(from) && !exists(to) {
			if err := i.Copy(from, to); err == nil {
				copied = append(copied, name)
			}
		}
	}
	if len(copied) == 0 {
		return ""
	}
	return fmt.Sprintf("copied %s from %s (the folder of QNibble, the name before 2.0.0; it was left as it is)",
		strings.Join(copied, " and "), oldDir)
}

func find(wd, shared, home, goos string) Info {
	if wd != "" && wd != "/" && exists(filepath.Join(wd, QueriesFile)) {
		return Info{Dir: wd, Why: "the folder QNibbler was started from, which has " + QueriesFile}
	}
	err := ensureWritable(shared)
	if err == nil {
		return Info{Dir: shared, Why: "the shared data folder of this computer, for every user", Shared: true}
	}
	dir := "QNibbler"
	if home != "" {
		dir = filepath.Join(home, "QNibbler")
	}
	_ = os.MkdirAll(dir, 0o755)
	warn := fmt.Sprintf("The shared data folder %s cannot be used (%v), so the query library is not shared "+
		"with other users. An administrator creates it once and gives the users of QNibbler write access (e.g. a group)", shared, err)
	if goos == "linux" {
		warn += ": sudo ./install.sh does that, or: sudo mkdir -p " + shared + " && sudo chgrp <group> " + shared + " && sudo chmod 2775 " + shared
	} else if goos == "windows" {
		warn += ": give the users Modify rights on " + shared
	}
	return Info{Dir: dir, Why: "QNibbler in your home folder", Warning: warn + "."}
}

// ensureWritable creates the folder when it does not exist yet (where the
// system allows it) and checks that this user can write in it.
func ensureWritable(dir string) error {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o775); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, ".qnibbler_write_test")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

func exists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// SamePath reports whether two paths name the same file.
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return aa == bb
}

// Copy copies a file into the data folder with the data folder's rights. An
// existing target is not overwritten.
func (i Info) Copy(from, to string) error {
	if exists(to) {
		return fmt.Errorf("%s already exists", to)
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, i.FilePerm())
}
