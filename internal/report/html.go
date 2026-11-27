package report

import (
	_ "embed"
	"html/template"
	"io"
	"strings"

	"QNibbler/internal/resultset"
)

//go:embed report.html.tmpl
var reportTemplate string

var funcs = template.FuncMap{
	"chart":     chartHTML,
	"numcols":   numericColumns,
	"duration":  resultset.FormatDuration,
	"thousands": resultset.Thousands,
	"statuses":  func() []Status { return []Status{Crit, Error, Warn, OK, Info, Skipped} },
	"lower":     strings.ToLower,
	"trimsql":   func(s string) string { return strings.TrimSpace(s) },
	"add":       func(a, b int) int { return a + b },
}

var tmpl = template.Must(template.New("report").Funcs(funcs).Parse(reportTemplate))

// WriteHTML writes the report as one self-contained HTML page. Every value from
// the database is escaped by html/template.
func (r *Report) WriteHTML(w io.Writer) error {
	return tmpl.Execute(w, r)
}
