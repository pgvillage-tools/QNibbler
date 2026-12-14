// Package status is the traffic light of a query result: a rule with warn
// and critical thresholds, and the status it gives. A query in the library
// can carry a rule ("status"); the health report and the Advisor use it, and
// the main window shows it after running the query.
//
//	"status": {"column": "cache_hit_pct", "warn_below": 99, "crit_below": 90, "message": "advice"}
//
// Rules: warn_above / crit_above / warn_below / crit_below (numbers, on the
// column of every row), warn_equals / crit_equals (text, any case; t/f match
// true/false), warn_if_rows / crit_if_rows (any row is a finding),
// warn_above_rows (more than n rows). The column is named by "column"; the
// older "col" (its position, from 0) is still read.
package status

import (
	"fmt"
	"strconv"
	"strings"

	"QNibbler/internal/resultset"
)

// Status is the outcome of a rule (or of running a check).
type Status int

const (
	Info    Status = iota // no rule: information only
	OK                    // rule passed
	Skipped               // not run (version) or not allowed (privileges)
	Warn
	Error // the query failed
	Crit
)

// String is the label shown to the user.
func (s Status) String() string {
	return [...]string{"Info", "OK", "Skipped", "Warning", "Error", "Critical"}[s]
}

// Class is the CSS class in the report.
func (s Status) Class() string {
	return [...]string{"info", "ok", "skipped", "warn", "error", "crit"}[s]
}

// Worse gives the more serious of two statuses.
func Worse(a, b Status) Status {
	if b > a {
		return b
	}
	return a
}

// Rule decides the status of a result.
type Rule struct {
	Column        string   `json:"column,omitempty"` // the column by name (preferred)
	Col           int      `json:"col,omitempty"`    // the column by position, when Column is empty
	WarnAbove     *float64 `json:"warn_above,omitempty"`
	CritAbove     *float64 `json:"crit_above,omitempty"`
	WarnBelow     *float64 `json:"warn_below,omitempty"`
	CritBelow     *float64 `json:"crit_below,omitempty"`
	WarnEquals    *string  `json:"warn_equals,omitempty"`
	CritEquals    *string  `json:"crit_equals,omitempty"`
	WarnIfRows    bool     `json:"warn_if_rows,omitempty"`
	CritIfRows    bool     `json:"crit_if_rows,omitempty"`
	WarnAboveRows *int     `json:"warn_above_rows,omitempty"`
	Message       string   `json:"message,omitempty"`
}

// HasValueRule reports whether the rule looks at the values of a column.
func (r *Rule) HasValueRule() bool {
	return r != nil && (r.WarnAbove != nil || r.CritAbove != nil || r.WarnBelow != nil ||
		r.CritBelow != nil || r.WarnEquals != nil || r.CritEquals != nil)
}

// IsEmpty reports whether the rule decides nothing.
func (r *Rule) IsEmpty() bool {
	return r == nil || (!r.HasValueRule() && !r.WarnIfRows && !r.CritIfRows && r.WarnAboveRows == nil)
}

// column finds the rule's column in the result (-1 if it is not there).
func (r *Rule) column(res *resultset.Result) int {
	if name := strings.TrimSpace(r.Column); name != "" {
		for i, c := range res.Columns {
			if strings.EqualFold(c, name) {
				return i
			}
		}
		return -1
	}
	if r.Col < 0 || r.Col >= len(res.Columns) {
		return -1
	}
	return r.Col
}

// Evaluate applies a rule to a result: the worst status of any row, and why
// ("app: cache_hit_pct = 85.10 (below 99)").
func Evaluate(rule *Rule, res *resultset.Result) (Status, string) {
	if rule.IsEmpty() || res == nil {
		return Info, "" // no rule, or an empty one ("No status" in a report)
	}
	n := len(res.Rows)
	status := OK
	reason := ""
	raise := func(s Status, why string) {
		if s > status {
			status, reason = s, why
		}
	}
	if rule.CritIfRows && n > 0 {
		raise(Crit, plural(n, "finding"))
	}
	if rule.WarnIfRows && n > 0 {
		raise(Warn, plural(n, "finding"))
	}
	if rule.WarnAboveRows != nil && n > *rule.WarnAboveRows {
		raise(Warn, fmt.Sprintf("%d rows (more than %d)", n, *rule.WarnAboveRows))
	}
	if rule.HasValueRule() && n > 0 {
		c := rule.column(res)
		if c < 0 {
			if rule.Column != "" {
				return Error, fmt.Sprintf("status column %q is not in the result", rule.Column)
			}
			return Error, fmt.Sprintf("status column %d does not exist", rule.Col)
		}
		col := res.Columns[c]
		for i := 0; i < n; i++ {
			if res.IsNull(i, c) {
				continue
			}
			cell := strings.TrimSpace(res.Rows[i][c])
			where := fmt.Sprintf("%s = %s", col, cell)
			if len(res.Columns) > 1 && c != 0 {
				where = fmt.Sprintf("%s: %s", res.Cell(i, 0), where)
			}
			if rule.CritEquals != nil && sameValue(cell, *rule.CritEquals) {
				raise(Crit, where)
			}
			if rule.WarnEquals != nil && sameValue(cell, *rule.WarnEquals) {
				raise(Warn, where)
			}
			v, ok := resultset.ParseNumber(cell)
			if !ok {
				continue
			}
			switch {
			case rule.CritAbove != nil && v > *rule.CritAbove:
				raise(Crit, fmt.Sprintf("%s (above %s)", where, num(*rule.CritAbove)))
			case rule.CritBelow != nil && v < *rule.CritBelow:
				raise(Crit, fmt.Sprintf("%s (below %s)", where, num(*rule.CritBelow)))
			case rule.WarnAbove != nil && v > *rule.WarnAbove:
				raise(Warn, fmt.Sprintf("%s (above %s)", where, num(*rule.WarnAbove)))
			case rule.WarnBelow != nil && v < *rule.WarnBelow:
				raise(Warn, fmt.Sprintf("%s (below %s)", where, num(*rule.WarnBelow)))
			}
		}
	}
	return status, reason
}

// sameValue compares case-insensitively; true/t and false/f are the same,
// so rules written for psql-style t/f keep working.
func sameValue(cell, want string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		switch s {
		case "t":
			return "true"
		case "f":
			return "false"
		}
		return s
	}
	return norm(cell) == norm(want)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
