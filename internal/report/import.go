package report

import (
	"fmt"
	"strings"

	"QNibbler/internal/querylib"
)

// Import… in the Report builder: a report file (.qnr) made elsewhere becomes
// a report here. Its queries are always copied, never linked to queries that
// are already in the library (a query of the same name may be another query),
// into one new folder at the top, so they are easy to find, change or delete
// together.

// ImportPrefix starts the name of the folder of an imported report.
const ImportPrefix = "Imported · "

// Imported says what Import did.
type Imported struct {
	Report  *Spec          // the report, with the numbers of the library and a free title
	Folder  *querylib.Node // the new folder with the copies
	Queries int            // the queries copied
}

// Import copies every query of the report file into lib, in a new folder at
// the top named after the report's title here: "Imported · <title>". titles
// are the reports that exist already (built-in ones too): the report gets a
// title that is not among them, " (2)" and so on, and the folder that title
// (a folder of that name left from before gets its own " (2)"). The copies
// get numbers of lib; the entries of the report and the look further of the
// copies point to the copies. lib is changed, not saved.
func (b *Bundle) Import(lib *querylib.Library, titles []string) (*Imported, error) {
	if len(b.Queries) == 0 {
		return nil, fmt.Errorf("%q holds no queries, so there is nothing to import", b.Report.Title)
	}
	title := freeName(strings.TrimSpace(b.Report.Title), titles)
	var top []string
	for _, n := range lib.Roots {
		top = append(top, n.Name)
	}
	folder := querylib.NewFolder(freeName(ImportPrefix+title, top))
	var names []string
	byFile := map[int]*querylib.Node{}
	for _, q := range b.Queries {
		n := &querylib.Node{Name: freeName(strings.TrimSpace(q.Name), names), Description: q.Description, SQL: q.SQL,
			GraphType: q.GraphType, LabCol: q.LabCol, ValCol: q.ValCol, ColCol: q.ColCol, HeatLayout: q.HeatLayout,
			Color: q.Color, Status: copyRule(q.Status), MinVersion: q.MinVersion}
		if n.Name == "" {
			n.Name = freeName(fmt.Sprintf("Query %d", q.ID), names)
		}
		names = append(names, n.Name)
		folder.Children = append(folder.Children, n)
		byFile[q.ID] = n
	}
	for _, c := range b.Report.Chapters {
		for _, e := range c.Queries {
			if byFile[e.Query] == nil {
				return nil, fmt.Errorf("chapter %q uses query %d, which is not in the report file", c.Title, e.Query)
			}
		}
	}
	if err := lib.Add(nil, folder, nil); err != nil {
		return nil, err
	}
	for _, q := range b.Queries {
		if s := byFile[q.See]; q.See != 0 && s != nil {
			byFile[q.ID].See = s.QueryID
		}
	}
	sp := b.Report.Clone()
	sp.Builtin = false
	sp.Title = title
	for _, c := range sp.Chapters {
		for _, e := range c.Queries {
			e.Query = byFile[e.Query].QueryID
		}
	}
	return &Imported{Report: sp, Folder: folder, Queries: len(b.Queries)}, nil
}

// freeName is name, or name (2), name (3) … : the first that is not taken.
func freeName(name string, taken []string) string {
	used := map[string]bool{}
	for _, t := range taken {
		used[t] = true
	}
	if !used[name] {
		return name
	}
	for i := 2; ; i++ {
		if c := fmt.Sprintf("%s (%d)", name, i); !used[c] {
			return c
		}
	}
}
