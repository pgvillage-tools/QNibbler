package config

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Settings file", func() {
	var dir string
	BeforeEach(func() { dir = GinkgoT().TempDir() })

	Context("a QNibble 1 file", func() {
		var p string
		var c Config
		BeforeEach(func() {
			p = filepath.Join(dir, "config.json")
			// as written by the Default Config button of QNibble 1
			legacy := "{\n  \"development_settings\": true,\n  \"QueryFile\": \"/Users/robert/queries.json\",\n  \"DefaultReport\": \"/Users/robert/report.html\"\n}"
			Expect(os.WriteFile(p, []byte(legacy), 0o644)).To(Succeed())
			var err error
			c, err = Load(p)
			Expect(err).NotTo(HaveOccurred())
		})

		It("keeps the old keys", func() {
			Expect(c.QueryFile).To(Equal("/Users/robert/queries.json"))
			Expect(c.DefaultReport).To(Equal("/Users/robert/report.html"))
		})

		It("fills in the defaults", func() {
			Expect(c.MaxRows).To(Equal(DefaultMaxRows))
			Expect(c.LastConnection.SSLMode).To(Equal("prefer"))
			Expect(c.AutoRunEnabled()).To(BeTrue())
		})

		It("writes no legacy keys and no password, and reads back what it wrote", func() {
			c.SetAutoRun(false)
			c.LastConnection.Host = "db.example"
			Expect(Save(p, c)).To(Succeed())
			data, err := os.ReadFile(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(data)).NotTo(ContainSubstring("development_settings"))
			Expect(strings.ToLower(string(data))).NotTo(ContainSubstring("password"))
			c2, err := Load(p)
			Expect(err).NotTo(HaveOccurred())
			Expect(c2.AutoRunEnabled()).To(BeFalse())
			Expect(c2.LastConnection.Host).To(Equal("db.example"))
		})
	})

	It("gives the defaults for a missing file", func() {
		c, err := Load(filepath.Join(dir, "none.json"))
		Expect(err).NotTo(HaveOccurred())
		Expect(c.MaxRows).To(Equal(DefaultMaxRows))
	})

	It("reports a broken file", func() {
		p := filepath.Join(dir, "bad.json")
		Expect(os.WriteFile(p, []byte("{nope"), 0o644)).To(Succeed())
		_, err := Load(p)
		Expect(err).To(HaveOccurred())
	})

	It("copies the settings of the old app folder once, then the new file wins", func() {
		old := filepath.Join(dir, LegacyAppName)
		Expect(os.MkdirAll(old, 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(old, "config.json"), []byte(`{"QueryFile":"/x/queries.json"}`), 0o600)).To(Succeed())
		p, err := pathIn(dir)
		Expect(err).NotTo(HaveOccurred())
		Expect(p).To(Equal(filepath.Join(dir, AppName, "config.json")))
		c, _ := Load(p)
		Expect(c.QueryFile).To(Equal("/x/queries.json"), "old settings copied")

		c.QueryFile = "/y.json"
		Expect(Save(p, c)).To(Succeed())
		p, _ = pathIn(dir)
		c, _ = Load(p)
		Expect(c.QueryFile).To(Equal("/y.json"), "the old settings must not overwrite the new ones")
	})
})
