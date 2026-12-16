package mdhtml_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/mdhtml"
)

var _ = Describe("The documentation folder of a package", func() {
	var src, dst string

	write := func(name, text string) {
		path := filepath.Join(src, name)
		Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
		Expect(os.WriteFile(path, []byte(text), 0o600)).To(Succeed())
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dst, name))
		Expect(err).NotTo(HaveOccurred())
		return string(data)
	}

	BeforeEach(func() {
		src, dst = GinkgoT().TempDir(), GinkgoT().TempDir()
		write("MANUAL.md", "# Manual\n\n## One\n\n## Two\n\n## Keyboard and tips\n\n- **F5** runs\n")
		write("sample-report.html", "<html>report</html>")
		write(".DS_Store", "x")
		write("._MANUAL.md", "x")
		write("extra/NOTES.md", "# Notes\n")
	})

	It("copies every file, makes a page of every .md and the jump pages", func() {
		files, err := mdhtml.BuildDocs(src, dst, []byte("png"), []string{"keyboard-and-tips"})
		Expect(err).NotTo(HaveOccurred())
		Expect(files).To(Equal([]string{
			"MANUAL-keyboard-and-tips.html", "MANUAL.html", "MANUAL.md",
			"extra/NOTES.html", "extra/NOTES.md", "sample-report.html"}))
		Expect(read("sample-report.html")).To(Equal("<html>report</html>"))
		Expect(read("MANUAL.html")).To(ContainSubstring(`<h2 id="keyboard-and-tips">`))
		Expect(read("MANUAL-keyboard-and-tips.html")).To(ContainSubstring(`url=MANUAL.html#keyboard-and-tips"`))
		Expect(read("MANUAL-keyboard-and-tips.html")).To(ContainSubstring("<title>Keyboard and tips</title>"))
	})

	It("leaves out hidden files and macOS ._ files", func() {
		_, err := mdhtml.BuildDocs(src, dst, nil, nil)
		Expect(err).NotTo(HaveOccurred())
		_, err = os.Stat(filepath.Join(dst, ".DS_Store"))
		Expect(os.IsNotExist(err)).To(BeTrue())
		_, err = os.Stat(filepath.Join(dst, "._MANUAL.md"))
		Expect(os.IsNotExist(err)).To(BeTrue())
	})

	It("makes every file readable by everyone, whatever the source", func() {
		_, err := mdhtml.BuildDocs(src, dst, nil, []string{"keyboard-and-tips"})
		Expect(err).NotTo(HaveOccurred())
		for _, name := range []string{"MANUAL.md", "MANUAL.html", "MANUAL-keyboard-and-tips.html", "sample-report.html"} {
			info, err := os.Stat(filepath.Join(dst, name))
			Expect(err).NotTo(HaveOccurred())
			Expect(info.Mode().Perm()).To(Equal(os.FileMode(0o644)), name)
		}
	})

	It("refuses a jump to a heading no document has, so a renamed chapter is noticed", func() {
		_, err := mdhtml.BuildDocs(src, dst, nil, []string{"keyboard-shortcuts"})
		Expect(err).To(MatchError(ContainSubstring(`"keyboard-shortcuts"`)))
	})

	It("names the pages", func() {
		Expect(mdhtml.HTMLName("MANUAL.md")).To(Equal("MANUAL.html"))
		Expect(mdhtml.JumpName("MANUAL.md", "keyboard-and-tips")).To(Equal("MANUAL-keyboard-and-tips.html"))
	})
})
