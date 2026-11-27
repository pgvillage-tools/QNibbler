// Package plan reads a PostgreSQL plan in JSON format (EXPLAIN (FORMAT JSON),
// with or without ANALYZE) and works out what the window shows: the steps as
// a tree, each step's own share of the cost or time, and findings in plain
// language (slow scans, wrong estimates, sorts that spill to disk, ...).
package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Node is one step of the plan.
type Node struct {
	Type     string // "Seq Scan", "Hash Join", ...
	Relation string
	Schema   string
	Alias    string
	Index    string
	Join     string // Inner, Left, Semi, ...
	Strategy string // Hashed, Sorted, ...
	Parent   string // Outer, Inner, InitPlan, SubPlan
	Subplan  string // "SubPlan 1", "InitPlan 2"
	CTE      string
	Function string

	StartupCost, TotalCost float64
	PlanRows               float64

	// with ANALYZE
	ActualTotal float64 // ms, per loop
	ActualRows  float64 // per loop
	Loops       float64
	NeverRun    bool // "never executed": loops = 0

	Conditions      []string // "Filter: …", "Index Cond: …", "Sort Key: …"
	RemovedByFilter float64  // per loop
	SortSpaceType   string
	SortSpaceUsed   float64 // kB
	HashBatches     float64
	OrigHashBatches float64
	PeakMemory      float64 // kB (Hash)
	WorkersPlanned  float64
	WorkersLaunched float64

	Children []*Node

	// worked out
	SelfCost float64 // own cost: total minus the children
	SelfTime float64 // own time in ms (all loops): inclusive minus the children
	Share    float64 // own share of the whole plan, 0..1
}

// Plan is a whole plan.
type Plan struct {
	Root      *Node
	Analyzed  bool    // EXPLAIN ANALYZE: actual times and rows
	Planning  float64 // ms (ANALYZE only)
	Execution float64 // ms (ANALYZE only)
	JSON      string  // the plan as PostgreSQL gave it
}

// Parse reads the JSON of EXPLAIN (FORMAT JSON).
func Parse(text string) (*Plan, error) {
	var top []map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &top); err != nil {
		return nil, fmt.Errorf("not a JSON plan: %w", err)
	}
	if len(top) == 0 {
		return nil, errors.New("the plan is empty")
	}
	raw, ok := top[0]["Plan"].(map[string]any)
	if !ok {
		return nil, errors.New("the plan has no \"Plan\"")
	}
	p := &Plan{JSON: strings.TrimSpace(text)}
	p.Planning, _ = top[0]["Planning Time"].(float64)
	p.Execution, _ = top[0]["Execution Time"].(float64)
	_, p.Analyzed = raw["Actual Loops"]
	p.Root = node(raw)
	p.compute()
	return p, nil
}

func str(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case []any:
		parts := make([]string, 0, len(v))
		for _, x := range v {
			parts = append(parts, fmt.Sprint(x))
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

func num(m map[string]any, k string) float64 {
	f, _ := m[k].(float64)
	return f
}

func node(m map[string]any) *Node {
	n := &Node{
		Type: str(m, "Node Type"), Relation: str(m, "Relation Name"), Schema: str(m, "Schema"),
		Alias: str(m, "Alias"), Index: str(m, "Index Name"), Join: str(m, "Join Type"),
		Strategy: str(m, "Strategy"), Parent: str(m, "Parent Relationship"), Subplan: str(m, "Subplan Name"),
		CTE: str(m, "CTE Name"), Function: str(m, "Function Name"),
		StartupCost: num(m, "Startup Cost"), TotalCost: num(m, "Total Cost"), PlanRows: num(m, "Plan Rows"),
		ActualTotal: num(m, "Actual Total Time"), ActualRows: num(m, "Actual Rows"), Loops: num(m, "Actual Loops"),
		RemovedByFilter: num(m, "Rows Removed by Filter"),
		SortSpaceType:   str(m, "Sort Space Type"), SortSpaceUsed: num(m, "Sort Space Used"),
		HashBatches: num(m, "Hash Batches"), OrigHashBatches: num(m, "Original Hash Batches"), PeakMemory: num(m, "Peak Memory Usage"),
		WorkersPlanned: num(m, "Workers Planned"), WorkersLaunched: num(m, "Workers Launched"),
	}
	if _, ok := m["Actual Loops"]; ok && n.Loops == 0 {
		n.NeverRun = true
	}
	for _, k := range []string{"Index Cond", "Recheck Cond", "Hash Cond", "Merge Cond", "Join Filter", "Filter", "Sort Key", "Group Key"} {
		if v := str(m, k); v != "" {
			n.Conditions = append(n.Conditions, k+": "+v)
		}
	}
	if kids, ok := m["Plans"].([]any); ok {
		for _, k := range kids {
			if km, ok := k.(map[string]any); ok {
				n.Children = append(n.Children, node(km))
			}
		}
	}
	return n
}

// inclusive time of a node over all its loops (ms)
func (n *Node) inclusive() float64 { return n.ActualTotal * math.Max(n.Loops, 0) }

func (p *Plan) compute() {
	var walk func(n *Node)
	walk = func(n *Node) {
		n.SelfCost, n.SelfTime = n.TotalCost, n.inclusive()
		for _, c := range n.Children {
			walk(c)
			if c.Parent != "InitPlan" && c.Parent != "SubPlan" {
				n.SelfCost -= c.TotalCost
			}
			n.SelfTime -= c.inclusive()
		}
		n.SelfCost = math.Max(n.SelfCost, 0)
		n.SelfTime = math.Max(n.SelfTime, 0)
	}
	walk(p.Root)
	total := p.Root.TotalCost
	if p.Analyzed {
		total = p.Root.inclusive()
	}
	for _, r := range p.Rows() {
		n := r.Node
		v := n.SelfCost
		if p.Analyzed {
			v = n.SelfTime
		}
		if total > 0 {
			n.Share = math.Min(v/total, 1)
		}
	}
}

// Row is a node with its depth, in display order.
type Row struct {
	Depth int
	Node  *Node
}

// Rows gives the nodes top-down, depth first.
func (p *Plan) Rows() []Row {
	var out []Row
	var walk func(n *Node, d int)
	walk = func(n *Node, d int) {
		out = append(out, Row{d, n})
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(p.Root, 0)
	return out
}

// Label is the name of a step: "Seq Scan on orders o", "Hash Join (Inner)", ...
func (n *Node) Label() string {
	var b strings.Builder
	if n.Subplan != "" {
		b.WriteString(n.Subplan + ": ")
	}
	b.WriteString(n.Type)
	if n.Join != "" && n.Join != "Inner" {
		b.WriteString(" (" + n.Join + ")")
	}
	if n.Strategy != "" && n.Strategy != "Plain" {
		b.WriteString(" (" + n.Strategy + ")")
	}
	if n.Index != "" {
		b.WriteString(" using " + n.Index)
	}
	switch {
	case n.Relation != "":
		b.WriteString(" on " + n.Relation)
		if n.Alias != "" && n.Alias != n.Relation {
			b.WriteString(" " + n.Alias)
		}
	case n.CTE != "":
		b.WriteString(" on " + n.CTE)
	case n.Function != "":
		b.WriteString(" on " + n.Function + "()")
	}
	return b.String()
}

// RowsText: "12 rows (estimated 1,234)" with ANALYZE, else "1,234 rows (estimated)".
func (n *Node) RowsText(analyzed bool) string {
	if !analyzed {
		return thousands(n.PlanRows) + " rows (est.)"
	}
	if n.NeverRun {
		return "never executed"
	}
	s := thousands(n.ActualRows) + " rows (est. " + thousands(n.PlanRows) + ")"
	if n.Loops > 1 {
		s += " × " + thousands(n.Loops) + " loops"
	}
	return s
}

// Misestimate: how far off the row estimate was (>= 1; 1 = right), with ANALYZE.
func (n *Node) Misestimate() float64 {
	if n.NeverRun || n.Loops == 0 {
		return 1
	}
	est, act := math.Max(n.PlanRows, 1), math.Max(n.ActualRows, 1)
	return math.Max(est/act, act/est)
}

// Finding is a remark about the plan.
type Finding struct {
	Warn   bool // a likely problem (else information)
	Text   string
	Node   *Node
	Advice Advice // what to do about it (suggestion to copy, queries to look)
}

// Findings looks for the usual causes of slow queries.
func (p *Plan) Findings() []Finding {
	var out []Finding
	add := func(warn bool, n *Node, format string, a ...any) *Finding {
		out = append(out, Finding{Warn: warn, Text: fmt.Sprintf(format, a...), Node: n})
		return &out[len(out)-1]
	}
	rows := p.Rows()
	// the heaviest step
	heavy := rows[0].Node
	for _, r := range rows {
		if r.Node.Share > heavy.Share {
			heavy = r.Node
		}
	}
	what := "of the estimated cost"
	if p.Analyzed {
		what = "of the time"
	}
	if heavy.Share >= 0.3 && len(rows) > 1 {
		add(false, heavy, "%d%% %s is spent in: %s.", int(math.Round(heavy.Share*100)), what, heavy.Label())
	}
	// steps below a Limit stop early on purpose: their row counts say nothing
	underLimit := map[*Node]bool{}
	var mark func(n *Node, below bool)
	mark = func(n *Node, below bool) {
		underLimit[n] = below
		for _, c := range n.Children {
			mark(c, below || n.Type == "Limit")
		}
	}
	mark(p.Root, false)
	for _, r := range rows {
		n := r.Node
		table := n.Relation
		if n.Schema != "" && n.Schema != "public" {
			table = n.Schema + "." + n.Relation
		}
		filter := ""
		for _, c := range n.Conditions {
			if strings.HasPrefix(c, "Filter: ") {
				filter = strings.TrimPrefix(c, "Filter: ")
			}
		}
		switch {
		case p.Analyzed && n.Type == "Seq Scan" && filter != "" &&
			n.RemovedByFilter*n.Loops >= 10000 && n.RemovedByFilter >= 4*n.ActualRows: // 80% or more thrown away
			add(true, n, "Seq Scan on %s reads %s rows and throws away %s of them (filter %s): an index on the filter columns may help.",
				table, thousands((n.ActualRows+n.RemovedByFilter)*n.Loops), thousands(n.RemovedByFilter*n.Loops), filter).Advice = advise(n, "filter")
		case !p.Analyzed && n.Type == "Seq Scan" && filter != "" && n.Share >= 0.3 &&
			n.TotalCost >= 1000 && !systemSchema(n.Schema): // cheap scans and catalogs: no advice
			add(true, n, "Seq Scan on %s with filter %s takes %d%% of the cost: an index on the filter columns may help.",
				table, filter, int(math.Round(n.Share*100))).Advice = advise(n, "filter")
		}
		if n.Type == "Seq Scan" && n.Loops >= 100 {
			add(true, n, "Seq Scan on %s runs %s times (inside a loop): an index on the join column usually helps.",
				table, thousands(n.Loops)).Advice = advise(n, "loop")
		}
		if p.Analyzed && n.Misestimate() >= 10 && math.Max(n.PlanRows, n.ActualRows) >= 1000 && !childMisestimated(n) && !underLimit[n] {
			hint := "the statistics may be out of date"
			if n.Relation != "" {
				hint += " (ANALYZE " + table + ")"
			}
			add(true, n, "%s: estimated %s rows, got %s (%s× off); %s, so the planner may pick a poor plan.",
				n.Label(), thousands(n.PlanRows), thousands(n.ActualRows), thousands(math.Round(n.Misestimate())), hint).Advice = advise(n, "estimate")
		}
		if n.SortSpaceType == "Disk" {
			add(true, n, "%s spilled to disk (%s kB): a larger work_mem would keep it in memory.", n.Label(), thousands(n.SortSpaceUsed)).Advice = spillAdvice(n.SortSpaceUsed)
		}
		if n.HashBatches > 1 {
			add(true, n, "%s used %s batches (spilled to disk): a larger work_mem would keep it in memory.", n.Label(), thousands(n.HashBatches)).Advice = spillAdvice(n.PeakMemory * n.HashBatches)
		}
		if n.WorkersPlanned > 0 && n.WorkersLaunched < n.WorkersPlanned && p.Analyzed {
			add(false, n, "%s: %s of %s parallel workers were started (max_parallel_workers may be reached).",
				n.Label(), thousands(n.WorkersLaunched), thousands(n.WorkersPlanned)).Advice = parallelAdvice()
		}
	}
	// the "x% is spent in" line adds nothing when a warning names the same step
	warned := map[*Node]bool{}
	for _, f := range out {
		if f.Warn {
			warned[f.Node] = true
		}
	}
	keep := out[:0]
	for _, f := range out {
		if f.Warn || !warned[f.Node] || !strings.Contains(f.Text, " is spent in: ") {
			keep = append(keep, f)
		}
	}
	out = keep
	// warnings first, then by share
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Warn != out[j].Warn {
			return out[i].Warn
		}
		return out[i].Node.Share > out[j].Node.Share
	})
	return out
}

// systemSchema: the system catalogs, where an index is no advice.
func systemSchema(s string) bool {
	return s == "pg_catalog" || s == "information_schema" || strings.HasPrefix(s, "pg_toast")
}

// childMisestimated: a step below n is already far off, so n's wrong estimate
// is only a consequence (only the first wrong step is reported).
func childMisestimated(n *Node) bool {
	for _, c := range n.Children {
		if c.Misestimate() >= 10 || childMisestimated(c) {
			return true
		}
	}
	return false
}

// Text gives the plan as indented text, like psql shows it.
func (p *Plan) Text() string {
	var b strings.Builder
	for _, r := range p.Rows() {
		n := r.Node
		pad := strings.Repeat("      ", r.Depth)
		arrow := ""
		if r.Depth > 0 {
			arrow = "->  "
		}
		fmt.Fprintf(&b, "%s%s%s  (cost=%.2f..%.2f rows=%.0f)", pad, arrow, n.Label(), n.StartupCost, n.TotalCost, n.PlanRows)
		if p.Analyzed {
			if n.NeverRun {
				b.WriteString(" (never executed)")
			} else {
				fmt.Fprintf(&b, " (actual time=%.3f rows=%.0f loops=%.0f)", n.ActualTotal, n.ActualRows, n.Loops)
			}
		}
		b.WriteString("\n")
		for _, c := range n.Conditions {
			fmt.Fprintf(&b, "%s      %s\n", pad, c)
		}
	}
	if p.Analyzed {
		fmt.Fprintf(&b, "Planning Time: %.3f ms\nExecution Time: %.3f ms\n", p.Planning, p.Execution)
	}
	return b.String()
}

// Summary: one line about the whole plan.
func (p *Plan) Summary() string {
	if p.Analyzed {
		return fmt.Sprintf("Executed in %s ms (planning %s ms) · %s",
			ms(p.Execution), ms(p.Planning), p.Root.RowsText(true))
	}
	return fmt.Sprintf("Estimated cost %s · %s · not executed (Explain analyze runs it)",
		thousands(math.Round(p.Root.TotalCost)), p.Root.RowsText(false))
}

func ms(v float64) string {
	if v >= 100 {
		return thousands(math.Round(v))
	}
	return fmt.Sprintf("%.2f", v)
}

// thousands: 1234567 → "1,234,567" (rounded to whole numbers).
func thousands(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}
