package mdhtml_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/mdhtml"
)

var _ = Describe("Markdown to HTML", func() {
	render := func(md string) string {
		out, _ := mdhtml.Render(md)
		return out
	}

	Describe("headings", func() {
		It("gives every heading an id as GitHub does", func() {
			Expect(mdhtml.Slug("Keyboard and tips")).To(Equal("keyboard-and-tips"))
			Expect(mdhtml.Slug("Reports on a server: QNReporter")).To(Equal("reports-on-a-server-qnreporter"))
			Expect(mdhtml.Slug("Data folder and settings")).To(Equal("data-folder-and-settings"))
		})
		It("writes the heading with its id and lists it", func() {
			out, heads := mdhtml.Render("# Manual\n\n## Keyboard and tips\n\n### The `.qnr` file")
			Expect(out).To(ContainSubstring(`<h1 id="manual">Manual</h1>`))
			Expect(out).To(ContainSubstring(`<h2 id="keyboard-and-tips">Keyboard and tips</h2>`))
			Expect(out).To(ContainSubstring(`<h3 id="the-qnr-file">The <code>.qnr</code> file</h3>`))
			Expect(heads).To(HaveLen(3))
			Expect(heads[1]).To(Equal(mdhtml.Heading{Level: 2, Text: "Keyboard and tips", ID: "keyboard-and-tips"}))
		})
		It("numbers a second heading with the same text", func() {
			out := render("## Tools\n\n## Tools")
			Expect(out).To(ContainSubstring(`id="tools"`))
			Expect(out).To(ContainSubstring(`id="tools-1"`))
		})
	})

	Describe("blocks", func() {
		It("joins the lines of a paragraph", func() {
			Expect(render("one\ntwo\n\nthree")).To(Equal("<p>one two</p>\n<p>three</p>\n"))
		})
		It("makes lists, with the next lines of an item", func() {
			Expect(render("- **Run**: runs\n  the query\n- Stop")).To(Equal(
				"<ul>\n<li><strong>Run</strong>: runs the query</li>\n<li>Stop</li>\n</ul>\n"))
			Expect(render("1. Connect.\n2. Pick a query.")).To(Equal(
				"<ol>\n<li>Connect.</li>\n<li>Pick a query.</li>\n</ol>\n"))
		})
		It("ends a paragraph where a list starts", func() {
			Expect(render("Select a query for:\n- Show")).To(Equal(
				"<p>Select a query for:</p>\n<ul>\n<li>Show</li>\n</ul>\n"))
		})
		It("makes a table with a header", func() {
			out := render("| System | Data folder |\n|---|---|\n| macOS | `/Users/Shared/QNibbler` |\n| Linux | `a|b` |")
			Expect(out).To(ContainSubstring("<thead>\n<tr><th>System</th><th>Data folder</th></tr>\n</thead>"))
			Expect(out).To(ContainSubstring("<tbody>\n<tr><td>macOS</td><td><code>/Users/Shared/QNibbler</code></td></tr>"))
			Expect(out).To(ContainSubstring("<td><code>a|b</code></td>"))
			Expect(out).NotTo(ContainSubstring("---"))
		})
		It("keeps code blocks as they are, escaped", func() {
			Expect(render("```sh\nQNReporter --out <x> & y\n```")).To(Equal(
				"<pre><code>QNReporter --out &lt;x&gt; &amp; y</code></pre>\n"))
		})
		It("draws a line for ---", func() {
			Expect(render("text\n\n---\nNibble-IT")).To(Equal("<p>text</p>\n<hr>\n<p>Nibble-IT</p>\n"))
		})
	})

	Describe("text in a line", func() {
		It("knows bold, italic, code and links", func() {
			Expect(mdhtml.Inline("**Run** and *File › Settings…* or `F5`, see [the site](https://www.nibble-it.nl)")).To(Equal(
				`<strong>Run</strong> and <em>File › Settings…</em> or <code>F5</code>, see <a href="https://www.nibble-it.nl">the site</a>`))
		})
		It("escapes everything else, also inside code", func() {
			Expect(mdhtml.Inline(`<script>alert("x")</script> and ` + "`<b>`")).To(Equal(
				`&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; and <code>&lt;b&gt;</code>`))
		})
		It("leaves a lone * or ` alone", func() {
			Expect(mdhtml.Inline("5 * 3 and a ` here")).To(Equal("5 * 3 and a ` here"))
		})
		It("gives the plain text of a line", func() {
			Expect(mdhtml.Plain("**Run** `F5` [site](x)")).To(Equal("Run F5 site"))
		})
	})

	Describe("the page", func() {
		md := "# QNibbler user manual\n\nIntro.\n\n## One\n\n## Two\n\n## Keyboard and tips\n"

		It("has the title, the logo inside the page and a list of the chapters", func() {
			page := mdhtml.Page(md, []byte{0x89, 'P', 'N', 'G'})
			Expect(page).To(HavePrefix("<!DOCTYPE html>"))
			Expect(page).To(ContainSubstring("<title>QNibbler user manual</title>"))
			Expect(page).To(ContainSubstring(`<img src="data:image/png;base64,iVBORw==" alt="Nibble-IT">`))
			Expect(page).To(ContainSubstring(`<li><a href="#keyboard-and-tips">Keyboard and tips</a></li>`))
			Expect(strings.Index(page, `class="toc"`)).To(BeNumerically("<", strings.Index(page, `<h2 id="one">`)))
			Expect(strings.Index(page, `<p>Intro.</p>`)).To(BeNumerically("<", strings.Index(page, `class="toc"`)))
		})
		It("fetches nothing from the internet", func() {
			page := mdhtml.Page(md, []byte("png"))
			Expect(page).NotTo(ContainSubstring(`src="http`))
			Expect(page).NotTo(ContainSubstring("@import"))
		})
		It("has no list of chapters for a short document", func() {
			Expect(mdhtml.Page("# Note\n\n## One\n\n## Two\n", nil)).NotTo(ContainSubstring(`class="toc"`))
		})
		It("makes a page that jumps to a heading", func() {
			j := mdhtml.Jump("MANUAL.html#keyboard-and-tips", "Keyboard and tips")
			Expect(j).To(ContainSubstring(`<meta http-equiv="refresh" content="0; url=MANUAL.html#keyboard-and-tips">`))
			Expect(j).To(ContainSubstring(`<a href="MANUAL.html#keyboard-and-tips">Keyboard and tips</a>`))
		})
	})

	It("ships nothing in docs/ that loads something from the internet", func() {
		entries, err := os.ReadDir("../../docs")
		Expect(err).NotTo(HaveOccurred())
		loads := regexp.MustCompile(`(?i)(src\s*=\s*["']?\s*(https?:)?//|url\(\s*["']?\s*(https?:)?//|@import|<link[^>]+href\s*=\s*["']?\s*(https?:)?//)`)
		n := 0
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			data, err := os.ReadFile(filepath.Join("../../docs", e.Name()))
			Expect(err).NotTo(HaveOccurred())
			Expect(loads.FindString(string(data))).To(BeEmpty(), e.Name())
			n++
		}
		Expect(n).To(BeNumerically(">=", 2))
	})

	It("ships a sample report made by this version", func() {
		data, err := os.ReadFile("../../docs/sample-report.html")
		Expect(err).NotTo(HaveOccurred())
		version, err := os.ReadFile("../../build/VERSION")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(data)).To(ContainSubstring("Generated by QNibbler "+strings.TrimSpace(string(version))+" "),
			"make a fresh sample report at every release (see README, Documentation)")
		Expect(string(data)).To(ContainSubstring("<title>Health report"))
	})

	It("reads the shipped manual: every chapter, the tips to jump to, and no Markdown left over", func() {
		md, err := os.ReadFile("../../docs/MANUAL.md")
		Expect(err).NotTo(HaveOccurred())
		out, heads := mdhtml.Render(string(md))
		var ids []string
		for _, h := range heads {
			if h.Level == 2 {
				ids = append(ids, h.ID)
			}
		}
		Expect(ids).To(ContainElement("keyboard-and-tips"))
		Expect(len(ids)).To(BeNumerically(">=", 8))
		Expect(out).NotTo(ContainSubstring("**"))
		Expect(out).NotTo(ContainSubstring("|---"))
		Expect(out).NotTo(MatchRegexp(`(?m)^<p>(- |#)`))
	})
})
