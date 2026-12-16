// Package mdhtml turns the Markdown of the shipped documentation (docs/*.md) into
// readable, self-contained HTML pages: the Nibble look of the reports, the logo inside
// the page, a table of contents, light and dark mode, and print layout. Nothing on the
// page comes from the internet.
//
// It reads the Markdown that the manual uses, no more: headings (# to ######),
// paragraphs, lists with - * or 1., tables, fenced code blocks, a line of --- and,
// inside text, **bold**, *italic*, `code` and [links](url). Anything else is shown as
// ordinary text. Only the Go standard library is used.
package mdhtml

import (
	"encoding/base64"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"
)

// Heading is a heading of the page, with the id it can be jumped to by
// (page.html#id).
type Heading struct {
	Level int
	Text  string // plain text, without Markdown
	ID    string
}

// Slug gives the id of a heading as GitHub makes it: lower case, a space becomes a
// dash, and only letters, digits, dashes and underscores are kept.
// "Keyboard and tips" → "keyboard-and-tips".
func Slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

var (
	reHeading = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	reBullet  = regexp.MustCompile(`^[-*]\s+(.*)$`)
	reNumber  = regexp.MustCompile(`^\d+[.)]\s+(.*)$`)
	reRule    = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})\s*$`)
	reTableSp = regexp.MustCompile(`^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	reBold    = regexp.MustCompile(`\*\*(.+?)\*\*`)
	reItalic  = regexp.MustCompile(`\*([^*\s](?:[^*]*[^*\s])?)\*`)
	reLink    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
)

// Render turns Markdown into the HTML of the page body, and lists its headings.
func Render(md string) (string, []Heading) {
	r := &renderer{ids: map[string]int{}}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			r.closeBlock()
		case strings.HasPrefix(trim, "```"):
			r.closeBlock()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			fmt.Fprintf(&r.out, "<pre><code>%s</code></pre>\n", html.EscapeString(strings.Join(code, "\n")))
		case reHeading.MatchString(trim) && !r.inItem(line):
			r.closeBlock()
			m := reHeading.FindStringSubmatch(trim)
			r.heading(len(m[1]), m[2])
		case reRule.MatchString(trim) && !r.inItem(line):
			r.closeBlock()
			r.out.WriteString("<hr>\n")
		case strings.HasPrefix(trim, "|") && !r.inItem(line):
			r.closeBlock()
			var rows []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, strings.TrimSpace(lines[i]))
			}
			i--
			r.table(rows)
		case reBullet.MatchString(trim) && !startsIndented(line):
			r.item("ul", reBullet.FindStringSubmatch(trim)[1])
		case reNumber.MatchString(trim) && !startsIndented(line):
			r.item("ol", reNumber.FindStringSubmatch(trim)[1])
		default: // a paragraph, or the next line of a list item
			r.para = append(r.para, trim)
		}
	}
	r.closeBlock()
	return r.out.String(), r.heads
}

type renderer struct {
	out   strings.Builder
	heads []Heading
	ids   map[string]int
	list  string   // "ul" or "ol" while in a list
	para  []string // the lines of the paragraph or list item being read
}

// inItem tells whether an indented line continues a list item.
func (r *renderer) inItem(line string) bool {
	return r.list != "" && startsIndented(line)
}

func startsIndented(line string) bool {
	return strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")
}

func (r *renderer) heading(level int, text string) {
	plain := Plain(text)
	id := Slug(plain)
	if n := r.ids[id]; n > 0 {
		r.ids[id] = n + 1
		id = fmt.Sprintf("%s-%d", id, n)
	} else {
		r.ids[id] = 1
	}
	r.heads = append(r.heads, Heading{Level: level, Text: plain, ID: id})
	fmt.Fprintf(&r.out, "<h%d id=\"%s\">%s</h%d>\n", level, id, Inline(text), level)
}

func (r *renderer) item(kind, text string) {
	if r.list != kind {
		r.closeBlock()
		r.list = kind
		fmt.Fprintf(&r.out, "<%s>\n", kind)
	} else {
		r.flush()
	}
	r.para = []string{text}
}

// flush writes the paragraph or list item that was being read.
func (r *renderer) flush() {
	if r.para == nil {
		return
	}
	text := Inline(strings.Join(r.para, " "))
	if r.list != "" {
		fmt.Fprintf(&r.out, "<li>%s</li>\n", text)
	} else {
		fmt.Fprintf(&r.out, "<p>%s</p>\n", text)
	}
	r.para = nil
}

func (r *renderer) closeBlock() {
	r.flush()
	if r.list != "" {
		fmt.Fprintf(&r.out, "</%s>\n", r.list)
		r.list = ""
	}
}

func (r *renderer) table(rows []string) {
	r.out.WriteString("<table>\n")
	body := false
	for n, row := range rows {
		if n == 1 && reTableSp.MatchString(row) {
			continue // the line under the header
		}
		tag := "td"
		if n == 0 {
			tag = "th"
			r.out.WriteString("<thead>\n")
		} else if !body {
			body = true
			r.out.WriteString("<tbody>\n")
		}
		r.out.WriteString("<tr>")
		for _, cell := range cells(row) {
			fmt.Fprintf(&r.out, "<%s>%s</%s>", tag, Inline(cell), tag)
		}
		r.out.WriteString("</tr>\n")
		if n == 0 {
			r.out.WriteString("</thead>\n")
		}
	}
	if body {
		r.out.WriteString("</tbody>\n")
	}
	r.out.WriteString("</table>\n")
}

// cells splits a table row on |, but not on a | inside `code`.
func cells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	row = strings.TrimSuffix(row, "|")
	var out []string
	var cur strings.Builder
	code := false
	for _, c := range row {
		switch {
		case c == '`':
			code = !code
			cur.WriteRune(c)
		case c == '|' && !code:
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(c)
		}
	}
	return append(out, strings.TrimSpace(cur.String()))
}

// Inline turns the Markdown inside a line into HTML: `code`, **bold**, *italic* and
// [links](url). Everything else is escaped, so text can never become HTML.
func Inline(s string) string {
	parts := strings.Split(s, "`")
	var b strings.Builder
	for n, p := range parts {
		switch {
		case n%2 == 1 && n < len(parts)-1:
			fmt.Fprintf(&b, "<code>%s</code>", html.EscapeString(p))
		case n%2 == 1: // an odd ` without its partner: keep it as it is
			b.WriteString("`" + format(p))
		default:
			b.WriteString(format(p))
		}
	}
	return b.String()
}

func format(s string) string {
	s = html.EscapeString(s)
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		return fmt.Sprintf(`<a href="%s">%s</a>`, p[2], p[1])
	})
	s = reBold.ReplaceAllString(s, "<strong>$1</strong>")
	return reItalic.ReplaceAllString(s, "<em>$1</em>")
}

// Plain is the text of a line without its Markdown, e.g. for a title or an id.
func Plain(s string) string {
	s = reLink.ReplaceAllString(s, "$1")
	return strings.NewReplacer("**", "", "*", "", "`", "").Replace(s)
}

// Page is a complete HTML page of a Markdown document: the title is its first heading,
// the logo (a PNG, may be empty) is inside the page, and a document with three or more
// chapters (## headings) gets a list of them before the first one.
func Page(md string, logo []byte) string {
	body, heads := Render(md)
	title := "QNibbler"
	var chapters []Heading
	for _, h := range heads {
		if h.Level == 1 && title == "QNibbler" {
			title = h.Text
		}
		if h.Level == 2 {
			chapters = append(chapters, h)
		}
	}
	if len(chapters) >= 3 {
		var toc strings.Builder
		toc.WriteString("<nav class=\"toc\"><div class=\"toc-title\">Contents</div>\n<ol>\n")
		for _, h := range chapters {
			fmt.Fprintf(&toc, "<li><a href=\"#%s\">%s</a></li>\n", h.ID, html.EscapeString(h.Text))
		}
		toc.WriteString("</ol></nav>\n")
		first := fmt.Sprintf("<h2 id=\"%s\">", chapters[0].ID)
		body = strings.Replace(body, first, toc.String()+first, 1)
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n<style>%s</style>\n</head>\n<body>\n<div class=\"container\">\n", html.EscapeString(title), css)
	if len(logo) > 0 {
		fmt.Fprintf(&b, "<header><a href=\"https://www.nibble-it.nl\"><img src=\"data:image/png;base64,%s\" alt=\"Nibble-IT\"></a></header>\n",
			base64.StdEncoding.EncodeToString(logo))
	}
	b.WriteString(body)
	b.WriteString("</div>\n</body>\n</html>\n")
	return b.String()
}

// Jump is a small page that opens another page at a heading at once
// (target is e.g. "MANUAL.html#keyboard-and-tips"). A program that opens a local
// file often loses the #heading of the link; it does not lose a whole file.
func Jump(target, title string) string {
	t := html.EscapeString(target)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0; url=%s">
<title>%s</title>
</head>
<body>
<p><a href="%s">%s</a></p>
</body>
</html>
`, t, html.EscapeString(title), t, html.EscapeString(title))
}

const css = `
  :root { --brand: #026E9F; --bg: #ffffff; --fg: #1d2733; --muted: #66717d; --line: #dde3e8;
          --zebra: #f4f7f9; --card: #f8fafb; }
  @media (prefers-color-scheme: dark) {
    :root { --bg: #14191f; --fg: #e3e8ed; --muted: #9aa6b2; --line: #2c353f; --zebra: #1a2129;
            --card: #1a2027; --brand: #3d9fd0; }
  }
  * { box-sizing: border-box; }
  body { margin: 0; background: var(--bg); color: var(--fg);
         font: 15px/1.6 -apple-system, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; }
  .container { margin: 0 auto; max-width: 900px; padding: 24px 28px 64px; }
  header img { height: 44px; }
  a { color: var(--brand); text-decoration: none; }
  a:hover { text-decoration: underline; }
  h1 { color: var(--brand); font-size: 28px; margin: 18px 0 8px; }
  h2 { color: var(--brand); font-size: 21px; margin: 40px 0 10px; padding-bottom: 6px;
       border-bottom: 2px solid var(--brand); }
  h3 { font-size: 16.5px; margin: 26px 0 6px; }
  p, li { max-width: 820px; }
  li { margin: 4px 0; }
  hr { border: 0; border-top: 1px solid var(--line); margin: 36px 0 12px; }
  hr + p { color: var(--muted); font-size: 13px; }
  code { font-family: ui-monospace, "SF Mono", Menlo, Consolas, monospace; font-size: 13px;
         background: var(--card); border: 1px solid var(--line); border-radius: 4px; padding: 0 4px;
         white-space: nowrap; }
  pre { background: var(--card); border: 1px solid var(--line); border-radius: 6px; padding: 10px 12px;
        overflow-x: auto; }
  pre code { border: 0; padding: 0; white-space: pre; }
  table { border-collapse: collapse; font-size: 14px; margin: 10px 0; }
  th, td { border: 1px solid var(--line); padding: 6px 10px; text-align: left; vertical-align: top; }
  thead th { background: var(--brand); color: #fff; font-weight: 600; }
  tbody tr:nth-child(even) { background: var(--zebra); }
  .toc { background: var(--card); border: 1px solid var(--line); border-radius: 8px;
         padding: 12px 18px; margin: 20px 0; }
  .toc-title { font-weight: 600; color: var(--muted); }
  .toc ol { columns: 2; margin: 6px 0 0; padding-left: 22px; }
  .toc li { break-inside: avoid; margin: 0 0 6px; }
  @media (max-width: 640px) { .toc ol { columns: 1; } }
  @media print {
    body { font-size: 12px; }
    .toc { break-after: page; }
    h2 { break-after: avoid; }
  }
`
