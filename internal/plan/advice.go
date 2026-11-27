package plan

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// The plan advisor: each finding can carry a suggestion (SQL to copy; never
// run by QNibbler, because it changes something) and follow-up queries that
// only read (to look at the indexes, statistics or settings involved).

// Look is a read-only query that helps to look into a finding.
type Look struct {
	Label string // "Show indexes of orders"
	Title string // title above the result
	SQL   string
}

// Advice is what the advisor proposes for a finding.
type Advice struct {
	Suggest     string // SQL to copy (may be empty)
	SuggestNote string // a word of caution about the suggestion
	Looks       []Look
}

// qualified gives schema.table, quoted where needed.
func (n *Node) qualified() string {
	if n.Schema == "" {
		return quoteIdent(n.Relation)
	}
	return quoteIdent(n.Schema) + "." + quoteIdent(n.Relation)
}

var plainIdent = regexp.MustCompile(`^[a-z_][a-z0-9_$]*$`)

func quoteIdent(s string) string {
	if plainIdent.MatchString(s) {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quoteLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// columnRef finds column references in a condition: alias.col, "col" or col,
// when followed by a comparison. Function calls and literals are skipped.
var columnRef = regexp.MustCompile(`(?:^|[\s(])(?:([A-Za-z_][\w$]*|"[^"]+")\.)?([A-Za-z_][\w$]*|"[^"]+")\s*(?:::[\w ]+)?\s*(?:=|<>|!=|<=|>=|<|>|~~\*?|!~~\*?|~\*?|\bIS\b|\bIN\b|\bLIKE\b|\bILIKE\b|\bBETWEEN\b)`)

// columnAfter finds a column right after a comparison: (o.id = x.ref).
var columnAfter = regexp.MustCompile(`(?:=|<>|!=|<=|>=|<|>)\s*(?:([A-Za-z_][\w$]*|"[^"]+")\.)?([A-Za-z_][\w$]*|"[^"]+")\s*(?:[)\s:]|$)`)

var notColumns = map[string]bool{"and": true, "or": true, "not": true, "any": true, "all": true, "array": true, "true": true, "false": true, "null": true}

// filterColumns: the columns of n's table used in its filter (or index/join
// condition), in order of appearance, without duplicates.
func (n *Node) filterColumns(prefixes ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range n.Conditions {
		match := false
		for _, p := range prefixes {
			if strings.HasPrefix(c, p+": ") {
				match = true
				c = strings.TrimPrefix(c, p+": ")
			}
		}
		if !match {
			continue
		}
		type ref struct {
			at        int
			qual, col string
		}
		var refs []ref
		for _, re := range []*regexp.Regexp{columnRef, columnAfter} {
			for _, idx := range re.FindAllStringSubmatchIndex(c, -1) {
				r := ref{at: idx[4]}
				if idx[2] >= 0 {
					r.qual = c[idx[2]:idx[3]]
				}
				r.col = c[idx[4]:idx[5]]
				refs = append(refs, r)
			}
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i].at < refs[j].at })
		for _, r := range refs {
			m := []string{"", r.qual, r.col}
			qual, col := strings.Trim(m[1], `"`), m[2]
			if qual != "" && qual != n.Alias && qual != n.Relation {
				continue // a column of another table (in a join condition)
			}
			if !strings.HasPrefix(col, `"`) && notColumns[strings.ToLower(col)] {
				continue
			}
			col = strings.Trim(col, `"`)
			if !seen[col] {
				seen[col] = true
				out = append(out, col)
			}
		}
	}
	return out
}

func indexLook(n *Node) Look {
	return Look{
		Label: "Show indexes of " + n.Relation,
		Title: "Indexes of " + n.qualified(),
		SQL: "select indexrelid::regclass::text as index_name,\n" +
			"       pg_size_pretty(pg_relation_size(indexrelid)) as size,\n" +
			"       idx_scan as scans,\n" +
			"       pg_get_indexdef(indexrelid) as definition\n" +
			"from pg_stat_all_indexes\n" +
			"where relid = " + quoteLiteral(n.qualified()) + "::regclass\n" +
			"order by 1",
	}
}

func statsLook(n *Node) Look {
	return Look{
		Label: "Show statistics of " + n.Relation,
		Title: "Statistics of " + n.qualified(),
		SQL: "select relname as table_name, n_live_tup as live_rows, n_dead_tup as dead_rows,\n" +
			"       n_mod_since_analyze as changed_since_analyze,\n" +
			"       last_analyze, last_autoanalyze, seq_scan, idx_scan\n" +
			"from pg_stat_all_tables\n" +
			"where relid = " + quoteLiteral(n.qualified()) + "::regclass",
	}
}

func settingsLook(label string, names ...string) Look {
	q := make([]string, len(names))
	for i, s := range names {
		q[i] = quoteLiteral(s)
	}
	return Look{
		Label: label,
		Title: label,
		SQL: "select name, setting, unit, source, short_desc\nfrom pg_settings\nwhere name in (" +
			strings.Join(q, ", ") + ")\norder by name",
	}
}

func createIndex(n *Node, cols []string) string {
	q := make([]string, len(cols))
	for i, c := range cols {
		q[i] = quoteIdent(c)
	}
	return "CREATE INDEX ON " + n.qualified() + " (" + strings.Join(q, ", ") + ");"
}

const indexCaution = "Check first: every index costs disk space and slows down writes. On a busy table, use CREATE INDEX CONCURRENTLY."

// advise fills in the advice of a finding; kind tells which rule found it.
func advise(n *Node, kind string) Advice {
	var a Advice
	if n.Relation == "" {
		return a
	}
	switch kind {
	case "filter":
		if cols := n.filterColumns("Filter"); len(cols) > 0 {
			a.Suggest, a.SuggestNote = createIndex(n, cols), indexCaution
		}
		a.Looks = []Look{indexLook(n), statsLook(n)}
	case "loop":
		if cols := n.filterColumns("Filter", "Join Filter", "Index Cond", "Hash Cond"); len(cols) > 0 {
			a.Suggest, a.SuggestNote = createIndex(n, cols), indexCaution
		}
		a.Looks = []Look{indexLook(n)}
	case "estimate":
		a.Suggest = "ANALYZE " + n.qualified() + ";"
		a.SuggestNote = "Refreshes the statistics of this table; it reads a sample of the table and is safe to run."
		a.Looks = []Look{statsLook(n)}
	}
	return a
}

// spillAdvice: a work_mem for this session that would keep the sort or hash in memory.
func spillAdvice(kb float64) Advice {
	mb := int(math.Ceil(kb * 2 / 1024))
	for _, step := range []int{4, 8, 16, 32, 64, 128, 256, 512, 1024} {
		if mb <= step {
			mb = step
			break
		}
	}
	return Advice{
		Suggest:     fmt.Sprintf("SET work_mem = '%dMB';  -- this session only; then run the query again", mb),
		SuggestNote: "work_mem is used per sort or hash, per session: raise it for one session or one role, not for the whole server.",
		Looks:       []Look{settingsLook("Show memory settings", "work_mem", "hash_mem_multiplier", "maintenance_work_mem", "temp_buffers")},
	}
}

func parallelAdvice() Advice {
	return Advice{Looks: []Look{settingsLook("Show parallel settings",
		"max_parallel_workers", "max_parallel_workers_per_gather", "max_worker_processes")}}
}
