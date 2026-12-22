package report

// A report file for QNReporter (.qnr): one report together with a copy of
// every query it uses, so it runs anywhere without the query library or
// reports.json. The queries are numbered 1, 2, 3 … inside the file only; the
// numbers of a library (which differ from user to user) never leave it.
//
//	{
//	  "format": "qnr", "version": 1,
//	  "generator": "QNibbler 2.12.0", "exported": "2026-12-15T09:30:00+01:00",
//	  "report":  { "title": …, "chapters": [ { "title": …, "queries": [ { "query": 1, … } ] } ] },
//	  "queries": [ { "id": 1, "from": "Overview / Server version and uptime", "name": …, "sql": … } ]
//	}

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"QNibbler/internal/params"
	"QNibbler/internal/querylib"
	"QNibbler/internal/status"
)

// Bundle file: the format name, the version this code writes and reads, and the extension.
const (
	BundleFormat  = "qnr"
	BundleVersion = 1
	BundleExt     = ".qnr"
)

// Bundle is a report with its queries.
type Bundle struct {
	Format    string         `json:"format"`
	Version   int            `json:"version"`
	Generator string         `json:"generator,omitempty"`
	Exported  string         `json:"exported,omitempty"`
	Report    *Spec          `json:"report"`
	Queries   []*BundleQuery `json:"queries"`
}

// BundleQuery is a copy of a query; ID and See are numbers inside the file.
// From is where it came from (for people reading the file; never looked up).
type BundleQuery struct {
	ID          int          `json:"id"`
	From        string       `json:"from,omitempty"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	SQL         string       `json:"sql"`
	GraphType   string       `json:"graph,omitempty"`
	LabCol      int          `json:"labelcol,omitempty"`
	ValCol      int          `json:"valcol,omitempty"`
	ColCol      int          `json:"colcol,omitempty"`
	HeatLayout  string       `json:"heat_layout,omitempty"`
	Color       string       `json:"color,omitempty"`
	Status      *status.Rule `json:"status,omitempty"`
	MinVersion  int          `json:"min_version,omitempty"`
	See         int          `json:"see,omitempty"`
}

// Left is an entry left out of an export, with the reason.
type Left struct{ Chapter, Title, Why string }

// Export makes the file for one report. Entries whose query is gone or needs
// {name} parameters are left out (and listed); chapters left empty go too.
func Export(sp *Spec, look Lookup, generator string, now time.Time) (*Bundle, []Left) {
	b := &Bundle{Format: BundleFormat, Version: BundleVersion, Generator: generator,
		Exported: now.Format(time.RFC3339), Report: sp.Clone()}
	b.Report.Builtin = false
	ids := map[*querylib.Node]int{} // a query used twice is copied once
	var queue []*querylib.Node
	add := func(n *querylib.Node, path string) int {
		if id, ok := ids[n]; ok {
			return id
		}
		q := &BundleQuery{ID: len(b.Queries) + 1, From: path, Name: n.Name, Description: n.Description, SQL: n.SQL,
			GraphType: n.Graph(), LabCol: n.LabCol, ValCol: n.ValCol, ColCol: n.ColCol, Color: n.Color,
			HeatLayout: wideLayout(n),
			Status:     copyRule(n.Status), MinVersion: n.MinVersion}
		b.Queries = append(b.Queries, q)
		ids[n] = q.ID
		queue = append(queue, n)
		return q.ID
	}
	var left []Left
	var chapters []*Chapter
	for _, c := range b.Report.Chapters {
		var kept []*Entry
		for _, e := range c.Queries {
			n, path := look(e.Query)
			title := e.Title
			switch {
			case n == nil || n.IsFolder():
				if title == "" {
					title = "Removed query"
				}
				left = append(left, Left{c.Title, title, "no longer in the library"})
				continue
			case len(params.Names(n.SQL)) > 0:
				if title == "" {
					title = n.Name
				}
				left = append(left, Left{c.Title, title, "needs {name} parameters"})
				continue
			}
			e.Query = add(n, path)
			kept = append(kept, e)
		}
		if len(kept) > 0 {
			c.Queries = kept
			chapters = append(chapters, c)
		}
	}
	b.Report.Chapters = chapters
	// look further: copied along (also its own look further), parameters excepted
	for i := 0; i < len(queue); i++ {
		n := queue[i]
		if n.See == 0 {
			continue
		}
		if s, path := look(n.See); s != nil && !s.IsFolder() && len(params.Names(s.SQL)) == 0 {
			b.Queries[ids[n]-1].See = add(s, path)
		}
	}
	return b, left
}

// copyRule copies a status rule (a report entry and a query may not share one).
func copyRule(r *status.Rule) *status.Rule {
	if r == nil {
		return nil
	}
	data, _ := json.Marshal(r)
	var c status.Rule
	_ = json.Unmarshal(data, &c)
	return &c
}

// Write writes the file (readable JSON).
func (b *Bundle) Write(w io.Writer) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}

// WriteFile writes the file to disk.
func (b *Bundle) WriteFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := b.Write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ParseBundle reads and checks a report file.
func ParseBundle(data []byte) (*Bundle, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil || b.Format != BundleFormat {
		return nil, fmt.Errorf("this is not a QNReporter report file (%s)", BundleExt)
	}
	if b.Version > BundleVersion {
		return nil, fmt.Errorf("this report file is format %d, made by a newer QNibbler; this program reads format %d and older: update it",
			b.Version, BundleVersion)
	}
	if b.Version < 1 {
		return nil, fmt.Errorf("this report file has no valid format version")
	}
	if b.Report == nil {
		return nil, fmt.Errorf("this report file holds no report")
	}
	if _, err := ParseSpecs(mustJSON(&Specs{Reports: []*Spec{b.Report}})); err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	for i, q := range b.Queries {
		if q == nil || q.ID <= 0 || seen[q.ID] {
			return nil, fmt.Errorf("query %d in the report file has no valid number", i+1)
		}
		if strings.TrimSpace(q.SQL) == "" {
			return nil, fmt.Errorf("query %d (%s) in the report file has no SQL", q.ID, q.Name)
		}
		seen[q.ID] = true
	}
	for _, c := range b.Report.Chapters {
		for _, e := range c.Queries {
			if !seen[e.Query] {
				return nil, fmt.Errorf("chapter %q uses query %d, which is not in the report file", c.Title, e.Query)
			}
		}
	}
	return &b, nil
}

// LoadBundle reads a report file from disk.
func LoadBundle(path string) (*Bundle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b, err := ParseBundle(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return b, nil
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

// Lookup finds the queries inside the file; their path is where they came from.
func (b *Bundle) Lookup() Lookup {
	nodes := map[int]*querylib.Node{}
	from := map[int]string{}
	for _, q := range b.Queries {
		nodes[q.ID] = &querylib.Node{Name: q.Name, Description: q.Description, SQL: q.SQL, QueryID: q.ID,
			GraphType: q.GraphType, LabCol: q.LabCol, ValCol: q.ValCol, ColCol: q.ColCol, Color: q.Color,
			HeatLayout: q.HeatLayout,
			Status:     q.Status, MinVersion: q.MinVersion, See: q.See}
		from[q.ID] = q.From
		if from[q.ID] == "" {
			from[q.ID] = q.Name
		}
	}
	return func(id int) (*querylib.Node, string) {
		if n := nodes[id]; n != nil {
			return n, from[id]
		}
		return nil, ""
	}
}

// wideLayout is the heat_layout of a query in a report file: "wide" or none.
func wideLayout(n *querylib.Node) string {
	if n.WideHeat() {
		return querylib.HeatWide
	}
	return ""
}
