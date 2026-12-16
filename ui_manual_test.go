package main

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/mdhtml"
)

var _ = Describe("The user manual in the Help menu", func() {
	var root string

	place := func(dir string) {
		Expect(os.MkdirAll(dir, 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(dir, "MANUAL.html"), []byte("<html>"), 0o644)).To(Succeed())
	}

	BeforeEach(func() {
		root = GinkgoT().TempDir()
	})

	It("is found inside the macOS app, so it moves along to Applications", func() {
		app := filepath.Join(root, "Applications", "QNibbler.app", "Contents")
		place(filepath.Join(app, "Resources", "docs"))
		path, _ := findDoc(filepath.Join(app, "MacOS", "QNibbler"), "MANUAL.html")
		Expect(path).To(Equal(filepath.Join(app, "Resources", "docs", "MANUAL.html")))
	})

	It("is found next to the program (Windows, an unpacked Linux package)", func() {
		place(filepath.Join(root, "QNibbler", "docs"))
		path, _ := findDoc(filepath.Join(root, "QNibbler", "QNibbler.exe"), "MANUAL.html")
		Expect(path).To(Equal(filepath.Join(root, "QNibbler", "docs", "MANUAL.html")))
	})

	It("is found where install.sh puts it on Linux", func() {
		place(filepath.Join(root, "usr", "local", "share", "doc", "qnibbler"))
		path, _ := findDoc(filepath.Join(root, "usr", "local", "bin", "QNibbler"), "MANUAL.html")
		Expect(path).To(Equal(filepath.Join(root, "usr", "local", "share", "doc", "qnibbler", "MANUAL.html")))
	})

	It("says where it looked when it is not there", func() {
		path, looked := findDoc(filepath.Join(root, "bin", "QNibbler"), "MANUAL.html")
		Expect(path).To(BeEmpty())
		Expect(looked).To(Equal([]string{
			filepath.Join(root, "bin", "docs"),
			filepath.Join(root, "Resources", "docs"),
			filepath.Join(root, "share", "doc", "qnibbler"),
		}))
	})

	It("does not take a folder with the name of the page", func() {
		Expect(os.MkdirAll(filepath.Join(root, "docs", "MANUAL.html"), 0o755)).To(Succeed())
		path, _ := findDoc(filepath.Join(root, "QNibbler"), "MANUAL.html")
		Expect(path).To(BeEmpty())
	})

	It("jumps to a chapter that the manual has and that the package build makes a page for", func() {
		md, err := os.ReadFile(filepath.Join("docs", manualFile))
		Expect(err).NotTo(HaveOccurred())
		_, heads := mdhtml.Render(string(md))
		var ids []string
		for _, h := range heads {
			ids = append(ids, h.ID)
		}
		Expect(ids).To(ContainElement(tipsID))
		script, err := os.ReadFile(filepath.Join("build", "package.sh"))
		Expect(err).NotTo(HaveOccurred())
		Expect(strings.Contains(string(script), "-jump "+tipsID)).To(BeTrue())
		Expect(mdhtml.JumpName(manualFile, tipsID)).To(Equal("MANUAL-keyboard-and-tips.html"))
	})
})
