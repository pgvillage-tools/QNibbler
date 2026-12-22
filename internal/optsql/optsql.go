// Package optsql handles optional parts of a query: a part in double
// brackets that is only used when its parameters have a value.
//
//	select usename, datname, state, query
//	from pg_stat_activity
//	where true
//	[[and usename = {username}]]
//	[[and datname = {database}]]
//
// A value fills its {name} safely, as in detail queries (package params: a
// literal with its quotes doubled, or {name:ident} for a name), and the
// brackets go; a part with an empty value is left out whole. A {name} outside
// double brackets is required.
//
// Double brackets only count when they hold a {name} and are not inside a
// string, a quoted name, a comment or a dollar-quoted body, so PostgreSQL's
// own brackets (tags[1], ARRAY[[1,2],[3,4]]) are left alone.
//
// The notation lives only in the SQL text: nothing in the query file marks
// it. Everything is in this package; QNibbler calls it at one point, just
// before a query runs (ui_optsql.go), so it can be taken out without a trace.
package optsql

import (
	"fmt"
	"strings"

	"QNibbler/internal/params"
)

// Names lists the parameters of sql in order, each once: required (outside
// double brackets) and optional (only inside them).
func Names(sql string) (required, optional []string) {
	parts, rest, err := split(sql)
	if err != nil {
		// an unclosed [[: every name counts as required, so nothing is left out unasked
		return params.Names(sql), nil
	}
	required = params.Names(rest)
	isReq := map[string]bool{}
	for _, n := range required {
		isReq[n] = true
	}
	seen := map[string]bool{}
	for _, p := range parts {
		for _, n := range params.Names(p) {
			if !isReq[n] && !seen[n] {
				seen[n] = true
				optional = append(optional, n)
			}
		}
	}
	return required, optional
}

// Has says whether sql has parameters at all.
func Has(sql string) bool { return len(params.Names(sql)) > 0 }

// Build makes the SQL to run from the values (by name; empty or only spaces
// is no value): optional parts with a value for every name in them are kept
// without their brackets, the others are left out; then the names are filled.
func Build(sql string, values map[string]string) (string, error) {
	value := func(name string) (string, bool) {
		v, ok := values[name]
		v = strings.TrimSpace(v)
		return v, ok && v != ""
	}
	var missing []string
	req, _ := Names(sql)
	for _, n := range req {
		if _, ok := value(n); !ok {
			missing = append(missing, "{"+n+"}")
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("%s needs a value: it is not in an optional part [[ … ]]", strings.Join(missing, ", "))
	}
	var b strings.Builder
	err := walk(sql, func(text string, part bool) {
		if !part {
			b.WriteString(text)
			return
		}
		for _, n := range params.Names(text) {
			if _, ok := value(n); !ok {
				return // left out whole
			}
		}
		b.WriteString(text)
	})
	if err != nil {
		return "", err
	}
	row := params.Row{}
	for _, n := range params.Names(b.String()) {
		v, _ := value(n)
		row.Columns = append(row.Columns, n)
		row.Values = append(row.Values, v)
	}
	out, err := params.Fill(b.String(), row)
	if err != nil {
		return "", err
	}
	return out, nil
}

// split gives the inside of the optional parts, and the text outside them.
func split(sql string) (parts []string, rest string, err error) {
	var b strings.Builder
	err = walk(sql, func(text string, part bool) {
		if part {
			parts = append(parts, text)
		} else {
			b.WriteString(text)
		}
	})
	return parts, b.String(), err
}

// walk calls f with the pieces of sql in order: plain text, and the inside of
// an optional part (without its brackets).
func walk(sql string, f func(text string, part bool)) error {
	n := len(sql)
	start := 0
	for i := 0; i < n; {
		if j := skip(sql, i); j > i {
			i = j
			continue
		}
		if sql[i] == '[' && i+1 < n && sql[i+1] == '[' {
			end := closing(sql, i+2)
			if end < 0 {
				if len(params.Names(sql[i:])) > 0 {
					return fmt.Errorf("line %d: [[ without ]] (an optional part ends with ]])", line(sql, i))
				}
				i++
				continue
			}
			inner := sql[i+2 : end]
			if len(params.Names(inner)) == 0 {
				i++ // PostgreSQL's own brackets, such as ARRAY[[1,2],[3,4]]
				continue
			}
			f(sql[start:i], false)
			f(inner, true)
			i = end + 2
			start = i
			continue
		}
		i++
	}
	f(sql[start:], false)
	return nil
}

// closing finds the ]] that ends a part, from i on, past strings and comments;
// -1 when there is none.
func closing(s string, i int) int {
	for i < len(s) {
		if j := skip(s, i); j > i {
			i = j
			continue
		}
		if s[i] == ']' && i+1 < len(s) && s[i+1] == ']' {
			return i
		}
		i++
	}
	return -1
}

func line(s string, i int) int { return strings.Count(s[:i], "\n") + 1 }

func isNameChar(c byte) bool {
	return c == '_' || c == '$' || (c|0x20) >= 'a' && (c|0x20) <= 'z' || c >= '0' && c <= '9'
}

// skip gives the end of a string, quoted name, comment or dollar-quoted body
// that starts at i, or i when none starts there.
func skip(s string, i int) int {
	n := len(s)
	c := s[i]
	switch {
	case c == '-' && i+1 < n && s[i+1] == '-':
		if j := strings.IndexByte(s[i:], '\n'); j >= 0 {
			return i + j
		}
		return n
	case c == '/' && i+1 < n && s[i+1] == '*':
		j, depth := i, 0
		for j < n {
			switch {
			case s[j] == '/' && j+1 < n && s[j+1] == '*':
				depth++
				j += 2
			case s[j] == '*' && j+1 < n && s[j+1] == '/':
				depth--
				j += 2
				if depth == 0 {
					return j
				}
			default:
				j++
			}
		}
		return n
	case c == '\'' || c == '"':
		escapes := c == '\'' && i > 0 && (s[i-1] == 'e' || s[i-1] == 'E') && (i < 2 || !isNameChar(s[i-2]))
		j := i + 1
		for j < n {
			if escapes && s[j] == '\\' && j+1 < n {
				j += 2
				continue
			}
			if s[j] == c {
				if j+1 < n && s[j+1] == c {
					j += 2
					continue
				}
				return j + 1
			}
			j++
		}
		return n
	case c == '$' && (i == 0 || !isNameChar(s[i-1])):
		j := i + 1
		for j < n && isNameChar(s[j]) && s[j] != '$' {
			j++
		}
		if j < n && s[j] == '$' && (j == i+1 || !(s[i+1] >= '0' && s[i+1] <= '9')) {
			tag := s[i : j+1]
			if end := strings.Index(s[j+1:], tag); end >= 0 {
				return j + 1 + end + len(tag)
			}
			return n
		}
	}
	return i
}

// Layout puts each optional part of SQL that was formatted (package sqlfmt)
// on a line of its own: sqlfmt sees [[ and ]] as brackets and writes
// "WHERE TRUE[[\n    AND a = {a}]]"; this makes it "WHERE TRUE\n    [[AND a = {a}]]".
// Only whitespace moves.
func Layout(formatted string) string {
	var b strings.Builder
	if err := walk(formatted, func(text string, part bool) {
		if !part {
			b.WriteString(text)
			return
		}
		rest := strings.TrimLeft(text, " \t")
		if strings.HasPrefix(rest, "\n") {
			nl := strings.TrimLeft(rest[1:], " \t")
			indent := rest[1 : len(rest)-len(nl)]
			b.WriteString("\n" + indent + "[[" + nl + "]]")
			return
		}
		b.WriteString("[[" + text + "]]")
	}); err != nil {
		return formatted
	}
	return b.String()
}
