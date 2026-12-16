package mdhtml

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// JumpName is the file of the page that opens a document at a heading:
// JumpName("MANUAL.md", "keyboard-and-tips") is "MANUAL-keyboard-and-tips.html".
func JumpName(md, id string) string {
	return strings.TrimSuffix(filepath.Base(md), filepath.Ext(md)) + "-" + id + ".html"
}

// HTMLName is the page made of a Markdown file: "MANUAL.md" → "MANUAL.html".
func HTMLName(md string) string {
	return strings.TrimSuffix(md, filepath.Ext(md)) + ".html"
}

// BuildDocs makes the documentation folder of a package: every file of src is copied
// to dst (subfolders too), every .md file also as a readable .html page, and for every
// heading id in jumps a page that opens it at that heading (see Jump). Files are
// readable by everyone (644). Hidden files (.DS_Store, macOS ._ files) are skipped. A
// jump to a heading that no document has is an error, so a renamed chapter cannot go
// unnoticed. It returns the files written, relative to dst.
func BuildDocs(src, dst string, logo []byte, jumps []string) ([]string, error) {
	var written []string
	found := map[string]string{} // heading id → the .md file (relative) that has it
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := writeFile(dst, rel, data); err != nil {
			return err
		}
		written = append(written, rel)
		if !strings.EqualFold(filepath.Ext(rel), ".md") {
			return nil
		}
		_, heads := Render(string(data))
		for _, h := range heads {
			if _, ok := found[h.ID]; !ok {
				found[h.ID] = rel
			}
		}
		page := HTMLName(rel)
		if err := writeFile(dst, page, []byte(Page(string(data), logo))); err != nil {
			return err
		}
		written = append(written, page)
		return nil
	})
	if err != nil {
		return written, err
	}
	for _, id := range jumps {
		md, ok := found[id]
		if !ok {
			return written, fmt.Errorf("no document in %s has a heading with id %q", src, id)
		}
		var title string
		data, _ := os.ReadFile(filepath.Join(src, md))
		_, heads := Render(string(data))
		for _, h := range heads {
			if h.ID == id {
				title = h.Text
				break
			}
		}
		name := filepath.Join(filepath.Dir(md), JumpName(md, id))
		target := filepath.Base(HTMLName(md)) + "#" + id
		if err := writeFile(dst, name, []byte(Jump(target, title))); err != nil {
			return written, err
		}
		written = append(written, name)
	}
	sort.Strings(written)
	return written, nil
}

func writeFile(dst, rel string, data []byte) error {
	path := filepath.Join(dst, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	return os.Chmod(path, 0o644) // also when the file was already there, or the umask is strict
}
