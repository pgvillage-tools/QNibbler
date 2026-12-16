package report

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"
	"strconv"
	"strings"

	"QNibbler/internal/resultset"
)

//go:embed report.html.tmpl
var reportTemplate string

// The Nibble logo is built into the program and written into every report as a
// data URI: the report needs no internet and always looks the same. It cannot
// be changed.
//
//go:embed nibble-logo.png
var logoPNG []byte

var logoSrc = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG))

var funcs = template.FuncMap{
	"chart":     chartHTML,
	"numcols":   numericColumns,
	"duration":  resultset.FormatDuration,
	"thousands": resultset.Thousands,
	"statuses":  func() []Status { return []Status{Crit, Error, Warn, OK, Info, Skipped} },
	"lower":     strings.ToLower,
	"trimsql":   func(s string) string { return strings.TrimSpace(s) },
	"add":       func(a, b int) int { return a + b },
	"plural":    plural,
	"logo":      func() template.URL { return logoSrc },
}

var tmpl = template.Must(template.New("report").Funcs(funcs).Parse(reportTemplate))

// WriteHTML writes the report as one self-contained HTML page. Every value from
// the database is escaped by html/template.
func (r *Report) WriteHTML(w io.Writer) error {
	return tmpl.Execute(w, r)
}

// plural: "1 warning", "4 warnings".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
