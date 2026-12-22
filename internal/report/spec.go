package report

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"QNibbler/internal/params"
	"QNibbler/internal/querylib"
	"QNibbler/internal/status"
)

// Reports are built from the query library: a report file says which queries
// go in which chapter, by their internal number, and how each is shown.
//
//	{"reports": [
//	  {"title": "Health report – Acme", "subtitle": "Production", "intro": "…",
//	   "chapters": [
//	     {"title": "Vacuum", "intro": "",
//	      "queries": [
//	        {"query": 33},
//	        {"query": 1004, "show": "table", "rows": 20, "title": "Tables with dead rows",
//	         "status": {"column": "dead_pct", "warn_above": 10}}]}]}]}
//
// show is table, chart or both (default: both when the query has a chart);
// rows limits the rows shown (default all); title replaces the query name;
// status replaces the query's own status rule in this report only.

// Show values of an entry.
const (
	ShowTable = "table"
	ShowChart = "chart"
	ShowBoth  = "both"
)

// Entry is a query in a chapter.
type Entry struct {
	Query  int          `json:"query"`
	Show   string       `json:"show,omitempty"`
	Rows   int          `json:"rows,omitempty"`
	Title  string       `json:"title,omitempty"`
	Status *status.Rule `json:"status,omitempty"`
}

// Chapter is a chapter of a report.
type Chapter struct {
	Title   string   `json:"title"`
	Intro   string   `json:"intro,omitempty"`
	Queries []*Entry `json:"queries"`
}

// Spec is a report: its title and chapters.
type Spec struct {
	Title    string     `json:"title"`
	Subtitle string     `json:"subtitle,omitempty"`
	Intro    string     `json:"intro,omitempty"`
	Chapters []*Chapter `json:"chapters"`
	// Builtin: one of the templates QNibbler ships (read-only).
	Builtin bool `json:"-"`
}

// Clone is a deep copy (an editable copy of a template, say).
func (sp *Spec) Clone() *Spec {
	data, _ := json.Marshal(sp)
	var out Spec
	_ = json.Unmarshal(data, &out)
	return &out
}

// Uses reports whether the report has a query with this number.
func (sp *Spec) Uses(id int) (chapter string, ok bool) {
	for _, c := range sp.Chapters {
		for _, e := range c.Queries {
			if e.Query == id {
				return c.Title, true
			}
		}
	}
	return "", false
}

// QueryCount is the number of queries in the report.
func (sp *Spec) QueryCount() int {
	n := 0
	for _, c := range sp.Chapters {
		n += len(c.Queries)
	}
	return n
}

//go:embed templates.json
var templatesJSON []byte

// Templates are the built-in reports: Health report and Quick check. Every
// call gives fresh copies.
func Templates() []*Spec {
	s, err := ParseSpecs(templatesJSON)
	if err != nil {
		panic("templates.json is broken: " + err.Error()) // caught by the tests
	}
	for _, sp := range s.Reports {
		sp.Builtin = true
	}
	return s.Reports
}

// Specs is a report file.
type Specs struct {
	Reports []*Spec `json:"reports"`

	path     string
	modTime  time.Time
	backedUp bool
}

// SpecsFileMode is the rights the report file and its .bak are written with
// (QNibbler sets 0664 in a shared data folder).
var SpecsFileMode os.FileMode = 0o644

// ErrReportsChanged: the report file was changed by something else since it was loaded.
var ErrReportsChanged = errors.New("the report file was changed outside QNibbler since it was loaded")

// ParseSpecs reads and checks a report file.
func ParseSpecs(data []byte) (*Specs, error) {
	var s Specs
	if strings.TrimSpace(string(data)) == "" {
		return &s, nil
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	for ri, sp := range s.Reports {
		if sp == nil || strings.TrimSpace(sp.Title) == "" {
			return nil, fmt.Errorf("report %d has no title", ri+1)
		}
		for ci, c := range sp.Chapters {
			if c == nil || strings.TrimSpace(c.Title) == "" {
				return nil, fmt.Errorf("report %q: chapter %d has no title", sp.Title, ci+1)
			}
			for qi, e := range c.Queries {
				if e == nil || e.Query <= 0 {
					return nil, fmt.Errorf("report %q, chapter %q: entry %d names no query", sp.Title, c.Title, qi+1)
				}
				switch e.Show {
				case "", ShowTable, ShowChart, ShowBoth:
				default:
					return nil, fmt.Errorf("report %q, chapter %q: show %q (use table, chart or both)", sp.Title, c.Title, e.Show)
				}
				if e.Rows < 0 {
					return nil, fmt.Errorf("report %q, chapter %q: rows %d", sp.Title, c.Title, e.Rows)
				}
			}
		}
	}
	return &s, nil
}

// LoadSpecs reads a report file; a missing file gives an empty one that saves there.
func LoadSpecs(path string) (*Specs, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Specs{path: path}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("report file: %w", err)
	}
	s, err := ParseSpecs(data)
	if err != nil {
		return nil, fmt.Errorf("report file %s: %w", path, err)
	}
	s.path = path
	if fi, err := os.Stat(path); err == nil {
		s.modTime = fi.ModTime()
	}
	return s, nil
}

// Path is the file the reports are saved to.
func (s *Specs) Path() string { return s.path }

// ChangedOnDisk reports whether the file was changed by something else since
// it was loaded or last saved.
func (s *Specs) ChangedOnDisk() bool {
	if s.path == "" || s.modTime.IsZero() {
		return false
	}
	fi, err := os.Stat(s.path)
	return err == nil && !fi.ModTime().Equal(s.modTime)
}

// Use is a place where a query is used: report and chapter.
type Use struct{ Report, Chapter string }

// UsesOf lists the reports that use any of the numbers.
func (s *Specs) UsesOf(ids ...int) []Use {
	var out []Use
	for _, sp := range s.Reports {
		for _, id := range ids {
			if ch, ok := sp.Uses(id); ok {
				out = append(out, Use{sp.Title, ch})
				break
			}
		}
	}
	return out
}

// Save writes the file. The first save of a session copies it to <file>.bak;
// a file changed by something else is not overwritten unless force is set.
func (s *Specs) Save(force bool) error {
	if s.path == "" {
		return errors.New("the reports have no file")
	}
	if fi, err := os.Stat(s.path); err == nil && !force && !s.modTime.IsZero() && !fi.ModTime().Equal(s.modTime) {
		return ErrReportsChanged
	}
	if !s.backedUp {
		if err := copyFileTo(s.path, s.path+".bak"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("making the backup %s.bak: %w", s.path, err)
		}
		s.backedUp = true
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".qnibbler-reports-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), SpecsFileMode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return err
	}
	if fi, err := os.Stat(s.path); err == nil {
		s.modTime = fi.ModTime()
	}
	return nil
}

func copyFileTo(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, SpecsFileMode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Lookup finds a query by its internal number, with the path the user knows
// it by ("Built-in / Activity / Blocked sessions"); nil when there is none.
type Lookup func(id int) (n *querylib.Node, path string)

// Problems of an entry, shown in the report instead of a result.
const (
	ProblemRemoved = "A query of this chapter is no longer in the library."
	ProblemParams  = "This query has {name} parameters (values from a master row, or asked when it runs), so it cannot run in a report."
)

// Build makes the report's run model from a report and the query libraries.
func Build(sp *Spec, look Lookup) *Definition {
	d := &Definition{Title: sp.Title, Subtitle: sp.Subtitle, Intro: sp.Intro}
	ids := map[string]bool{}
	for _, c := range sp.Chapters {
		g := Group{Title: c.Title, Intro: c.Intro}
		g.ID = strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(c.Title), "_"), "_")
		if g.ID == "" {
			g.ID = "chapter"
		}
		for ids[g.ID] {
			g.ID += "_"
		}
		ids[g.ID] = true
		for _, e := range c.Queries {
			g.Checks = append(g.Checks, buildCheck(e, look))
		}
		d.Groups = append(d.Groups, g)
	}
	return d
}

func buildCheck(e *Entry, look Lookup) Check {
	n, _ := look(e.Query)
	if n == nil || n.IsFolder() {
		title := e.Title
		if title == "" {
			title = "Removed query"
		}
		return Check{Title: title, Problem: ProblemRemoved}
	}
	c := Check{Title: n.Name, Explain: n.Description, SQL: n.SQL, MinVersion: n.MinVersion,
		Rule: n.Status, Show: e.Show, Rows: e.Rows, Query: n}
	if strings.TrimSpace(e.Title) != "" {
		c.Title = strings.TrimSpace(e.Title)
	}
	if e.Status != nil {
		c.Rule = e.Status
	}
	if len(params.Names(n.SQL)) > 0 {
		c.Problem = ProblemParams
		return c
	}
	if g := n.Graph(); g != "" {
		c.Chart = &ChartSpec{Type: g, Label: n.LabCol, Value: n.ValCol, Col: n.ColCol, Wide: n.WideHeat(), Color: n.Color}
	}
	if c.Show == "" {
		c.Show = ShowTable
		if c.Chart != nil {
			c.Show = ShowBoth
		}
	}
	if n.See != 0 {
		if s, path := look(n.See); s != nil {
			c.See, c.SeeQuery = path, s
		}
	}
	return c
}

// ShowsTable and ShowsChart: what the report shows of a check.
func (c Check) ShowsTable() bool { return c.Show != ShowChart || c.Chart == nil }
func (c Check) ShowsChart() bool { return c.Show != ShowTable && c.Chart != nil }

// Libraries looks a number up in the user's own library first, then in the
// built-in one; paths are as the tree shows them ("Built-in / …" for the
// built-in branch next to an own library). own may be nil, or the built-in
// library itself when there is no own file.
func Libraries(own, builtin *querylib.Library) Lookup {
	separate := own != nil && builtin != nil && own != builtin && own.Source != querylib.BuiltinSource
	return func(id int) (*querylib.Node, string) {
		if own != nil {
			if n := own.ByNumber(id); n != nil {
				return n, own.Path(n)
			}
		}
		if builtin != nil && (separate || own == nil) {
			if n := builtin.ByNumber(id); n != nil {
				if separate {
					return n, "Built-in / " + builtin.Path(n)
				}
				return n, builtin.Path(n)
			}
		}
		return nil, ""
	}
}
