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

var _ = Describe("The Storage settings", func() {
	It("default to dead rows, and an index share of 50 and 75 % from 8 MB", func() {
		c := Defaults()
		Expect(c.StorageByIndexAtStart()).To(BeFalse())
		Expect([]int{c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB}).To(Equal([]int{50, 75, 8}))
	})

	It("are read back, also a smallest size of 0", func() {
		p := filepath.Join(GinkgoT().TempDir(), "config.json")
		c := Defaults()
		c.StorageColour, c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB = StorageByIndex, 30, 60, 0
		Expect(Save(p, c)).To(Succeed())
		c2, err := Load(p)
		Expect(err).NotTo(HaveOccurred())
		Expect(c2.StorageByIndexAtStart()).To(BeTrue())
		Expect([]int{c2.IndexWarnPct, c2.IndexCritPct, c2.IndexMinMB}).To(Equal([]int{30, 60, 0}))
	})

	It("are the defaults in an older file, and after impossible limits", func() {
		dir := GinkgoT().TempDir()
		p := filepath.Join(dir, "config.json")
		Expect(os.WriteFile(p, []byte(`{"QueryFile":"/q.json"}`), 0o600)).To(Succeed())
		c, _ := Load(p)
		Expect([]int{c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB}).To(Equal([]int{50, 75, 8}))
		Expect(os.WriteFile(p, []byte(`{"StorageColour":"pink","IndexWarnPct":80,"IndexCritPct":70,"IndexMinMB":3}`), 0o600)).To(Succeed())
		c, _ = Load(p)
		Expect(c.StorageByIndexAtStart()).To(BeFalse())
		Expect([]int{c.IndexWarnPct, c.IndexCritPct, c.IndexMinMB}).To(Equal([]int{50, 75, 8}))
	})

	DescribeTable("check the limits",
		func(warn, crit, minMB int, wrong string) {
			err := CheckIndexLimits(warn, crit, minMB)
			if wrong == "" {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring(wrong)))
			}
		},
		Entry("the defaults", 50, 75, 8, ""),
		Entry("every table", 1, 99, 0, ""),
		Entry("0 %", 0, 75, 8, "from 1 to 99"),
		Entry("100 %", 50, 100, 8, "from 1 to 99"),
		Entry("warning not below critical", 75, 75, 8, "below the critical"),
		Entry("a negative size", 50, 75, -1, "0 MB or more"),
	)
})
