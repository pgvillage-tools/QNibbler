package connlist

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Saved connections", func() {
	var p string
	var l *List
	BeforeEach(func() {
		p = filepath.Join(GinkgoT().TempDir(), "connections.json")
		var err error
		l, err = Load(p, 0o664)
		Expect(err).NotTo(HaveOccurred())
		Expect(l.Conns).To(BeEmpty(), "a missing file is an empty list")
		Expect(l.Put(Conn{Name: "test", Host: "10.0.0.3", Database: "app", User: "rob", Color: "green"})).To(Succeed())
		Expect(l.Put(Conn{Name: "Prod", Host: "DB1.example", Port: "5432", Database: "app", User: "rob", Color: "red", Production: true})).To(Succeed())
		Expect(l.Put(Conn{Name: "acc", Host: "db2", Color: "none"})).To(Succeed())
	})

	It("refuses an empty name", func() {
		Expect(l.Put(Conn{Name: "  "})).NotTo(Succeed())
	})

	It("sorts the names", func() {
		Expect(l.Names()).To(Equal([]string{"acc", "Prod", "test"}))
	})

	It("finds a connection by place; host case and the default port do not matter", func() {
		c, ok := l.Find(Conn{Host: "db1.example", Database: "app", User: "rob"})
		Expect(ok).To(BeTrue())
		Expect(c.Name).To(Equal("Prod"))
		Expect(c.Production).To(BeTrue())
	})

	It("does not match another user", func() {
		_, ok := l.Find(Conn{Host: "db1.example", Database: "app", User: "someone"})
		Expect(ok).To(BeFalse())
	})

	It("replaces a connection by name, in any case", func() {
		Expect(l.Put(Conn{Name: "PROD", Host: "db1.example", Database: "app", User: "rob", Color: "purple", Production: true})).To(Succeed())
		Expect(l.Conns).To(HaveLen(3))
		c, _ := l.Get("prod")
		Expect(c.Color).To(Equal("purple"))
	})

	It("stores the colour none as empty", func() {
		c, _ := l.Get("acc")
		Expect(c.Color).To(BeEmpty())
	})

	It("gives the RGB of a colour, and none without a colour", func() {
		rgb, ok := (Conn{Color: "Red"}).RGB()
		Expect(ok).To(BeTrue())
		Expect(rgb.R).To(BeEquivalentTo(0xd6))
		_, ok = (Conn{}).RGB()
		Expect(ok).To(BeFalse())
	})

	Context("the file", func() {
		BeforeEach(func() {
			Expect(l.Put(Conn{Name: "PROD", Host: "db1.example", Database: "app", User: "rob", Color: "purple", Production: true})).To(Succeed())
			Expect(l.Delete("Test")).To(Succeed())
		})

		It("has no password field", func() {
			data, err := os.ReadFile(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(strings.ToLower(string(data))).NotTo(ContainSubstring("password"))
		})

		It("has the rights asked for", func() {
			fi, err := os.Stat(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(fi.Mode().Perm()).To(Equal(os.FileMode(0o664)))
		})

		It("loads back", func() {
			l2, err := Load(p, 0o664)
			Expect(err).NotTo(HaveOccurred())
			Expect(l2.Names()).To(Equal([]string{"acc", "PROD"}))
		})

		It("is refused when broken", func() {
			Expect(os.WriteFile(p, []byte("{broken"), 0o644)).To(Succeed())
			_, err := Load(p, 0o664)
			Expect(err).To(HaveOccurred())
		})
	})
})
