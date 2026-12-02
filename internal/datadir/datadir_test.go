package datadir

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = DescribeTable("The shared data folder per system",
	func(goos, want string) { Expect(sharedDir(goos, "")).To(Equal(want)) },
	Entry("macOS", "darwin", "/Users/Shared/QNibbler"),
	Entry("Linux", "linux", "/var/lib/qnibbler"),
	Entry("FreeBSD", "freebsd", "/var/lib/qnibbler"),
)

var _ = Describe("The shared data folder", func() {
	It("lies under ProgramData on Windows", func() {
		got := sharedDir("windows", "D:\\PD")
		Expect(got).To(HavePrefix("D:\\PD"))
		Expect(got).To(HaveSuffix("QNibbler"))
	})

	It("still knows the QNibble 1 names", func() {
		Expect(sharedDirNamed("darwin", "", legacyName, legacyNameLower)).To(Equal("/Users/Shared/QNibble"))
		Expect(sharedDirNamed("linux", "", legacyName, legacyNameLower)).To(Equal("/var/lib/qnibble"))
	})
})

var _ = Describe("Finding the data folder", func() {
	var base, wd, shared, home string
	BeforeEach(func() {
		base = GinkgoT().TempDir()
		wd = filepath.Join(base, "work")
		shared = filepath.Join(base, "shared", "qnibbler")
		home = filepath.Join(base, "home")
		Expect(os.MkdirAll(wd, 0o755)).To(Succeed())
		Expect(os.MkdirAll(home, 0o755)).To(Succeed())
	})

	It("takes the shared folder, and creates it when missing", func() {
		i := find(wd, shared, home, "linux")
		Expect(i.Shared).To(BeTrue())
		Expect(i.Dir).To(Equal(shared))
		Expect(i.Warning).To(BeEmpty())
		Expect(i.FilePerm()).To(Equal(os.FileMode(0o664)))
		fi, err := os.Stat(shared)
		Expect(err).NotTo(HaveOccurred())
		Expect(fi.IsDir()).To(BeTrue())
	})

	It("prefers a start folder with queries.json", func() {
		Expect(os.WriteFile(filepath.Join(wd, QueriesFile), []byte("[]"), 0o644)).To(Succeed())
		i := find(wd, shared, home, "linux")
		Expect(i.Dir).To(Equal(wd))
		Expect(i.Shared).To(BeFalse())
	})

	It("falls back to the home folder, with a warning, when the shared folder cannot be written", func() {
		// a file where the folder should be
		blocked := filepath.Join(base, "blocked")
		Expect(os.WriteFile(blocked, []byte("x"), 0o644)).To(Succeed())
		i := find(filepath.Join(base, "elsewhere"), filepath.Join(blocked, "qnibbler"), home, "linux")
		Expect(i.Shared).To(BeFalse())
		Expect(i.Dir).To(Equal(filepath.Join(home, "QNibbler")))
		Expect(i.Warning).To(ContainSubstring("sudo ./install.sh"))
		Expect(i.FilePerm()).To(Equal(os.FileMode(0o644)))
	})
})

var _ = Describe("Copy and SamePath", func() {
	var i Info
	var src string
	BeforeEach(func() {
		i = Info{Dir: GinkgoT().TempDir(), Shared: true}
		src = filepath.Join(GinkgoT().TempDir(), "mine.json")
		Expect(os.WriteFile(src, []byte(`[{"name":"x","sql":"select 1"}]`), 0o600)).To(Succeed())
	})

	It("copies a file, but never over an existing one", func() {
		Expect(i.Copy(src, i.QueryFile())).To(Succeed())
		fi, err := os.Stat(i.QueryFile())
		Expect(err).NotTo(HaveOccurred())
		Expect(fi.Size()).To(BeNumerically(">", 0))
		Expect(i.Copy(src, i.QueryFile())).NotTo(Succeed())
	})

	It("knows when two paths are the same file", func() {
		Expect(SamePath(i.QueryFile(), filepath.Join(i.Dir, ".", QueriesFile))).To(BeTrue())
		Expect(SamePath(src, i.QueryFile())).To(BeFalse())
		Expect(SamePath("", "")).To(BeFalse())
	})
})

var _ = Describe("Moving over from QNibble 1", func() {
	var oldDir string
	var i Info
	BeforeEach(func() {
		oldDir = GinkgoT().TempDir()
		i = Info{Dir: GinkgoT().TempDir(), Shared: true}
		Expect(os.WriteFile(filepath.Join(oldDir, QueriesFile), []byte(`[{"name":"mine","sql":"select 1"}]`), 0o644)).To(Succeed())
	})

	It("copies the query file, says so, and leaves the old one", func() {
		msg := i.migrate(oldDir)
		Expect(msg).To(ContainSubstring(QueriesFile))
		Expect(msg).NotTo(ContainSubstring(ChecksFile))
		data, err := os.ReadFile(i.QueryFile())
		Expect(err).NotTo(HaveOccurred())
		Expect(string(data)).To(ContainSubstring("mine"))
		_, err = os.Stat(filepath.Join(oldDir, QueriesFile))
		Expect(err).NotTo(HaveOccurred(), "the old file must stay")
	})

	It("copies nothing on a second start", func() {
		Expect(os.WriteFile(i.QueryFile(), []byte(`[]`), 0o644)).To(Succeed())
		Expect(i.migrate(oldDir)).To(BeEmpty())
		data, _ := os.ReadFile(i.QueryFile())
		Expect(string(data)).To(Equal("[]"), "the new file must not be overwritten")
	})

	It("copies nothing from the folder itself", func() {
		Expect(i.migrate(i.Dir)).To(BeEmpty())
	})
})
