package main

import (
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2/dialog"

	"QNibbler/internal/mdhtml"
)

// The user manual ships with QNibbler in a docs folder (made by build/package.sh from
// docs/ in the source): MANUAL.html, and MANUAL-keyboard-and-tips.html that opens it
// at the chapter Keyboard and tips. The Help menu opens them in the browser.
const (
	manualFile = "MANUAL.md"
	tipsID     = "keyboard-and-tips" // the id of the chapter; build/package.sh makes its page
)

// docsCandidates are the places of the docs folder, seen from the program itself:
// next to it (Windows, an unpacked Linux package), inside the app (macOS:
// QNibbler.app/Contents/MacOS → Contents/Resources/docs) and where install.sh puts it
// (Linux: <prefix>/bin → <prefix>/share/doc/qnibbler).
func docsCandidates(exe string) []string {
	dir := filepath.Dir(exe)
	return []string{
		filepath.Join(dir, "docs"),
		filepath.Clean(filepath.Join(dir, "..", "Resources", "docs")),
		filepath.Clean(filepath.Join(dir, "..", "share", "doc", "qnibbler")),
	}
}

// findDoc gives the path of a documentation page, or "" with the folders it looked in.
func findDoc(exe, name string) (string, []string) {
	dirs := docsCandidates(exe)
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", dirs
}

// openManual opens a page of the user manual in the browser.
func (u *appUI) openManual(name string) {
	exe, err := os.Executable()
	if err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
	}
	path, looked := findDoc(exe, name)
	if path == "" {
		dialog.ShowInformation("User manual", "The user manual was not found. It comes with the QNibbler package, "+
			"in its docs folder (on macOS inside QNibbler.app). Looked in:\n\n"+strings.Join(looked, "\n"), u.w)
		return
	}
	u.openFile(path)
}

func (u *appUI) showManual() { u.openManual(mdhtml.HTMLName(manualFile)) }

func (u *appUI) showTips() { u.openManual(mdhtml.JumpName(manualFile, tipsID)) }
