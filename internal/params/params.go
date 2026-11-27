// Package params fills placeholders in a detail query with values from the
// clicked row of its master query:
//
//	{column}        the value as an SQL literal: 'text' (quotes doubled), or NULL
//	{column:ident}  the value as an SQL identifier: "name" (quotes doubled)
//
// Values are never pasted in as loose text, so a value cannot change the
// query. Placeholders inside string literals, quoted identifiers, comments
// and dollar-quoted bodies are left alone, as is anything in braces that is
// not a name (such as the array literal '{1,2}').
package params

import (
	"fmt"
	"strings"
)

// Row is one row of the master result.
type Row struct {
	Columns []string
	Values  []string
	Nulls   []bool
}

func (r Row) lookup(name string) (string, bool, error) {
	idx := -1
	for i, c := range r.Columns {
		if c == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i, c := range r.Columns {
			if strings.EqualFold(c, name) {
				idx = i
				break
			}
		}
	}
	if idx < 0 || idx >= len(r.Values) {
		return "", false, fmt.Errorf("the detail query uses {%s}, but the master query has no column %q (its columns: %s)",
			name, name, strings.Join(r.Columns, ", "))
	}
	null := idx < len(r.Nulls) && r.Nulls[idx]
	return r.Values[idx], null, nil
}

// Literal quotes a value as an SQL string literal.
func Literal(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }

// Ident quotes a value as an SQL identifier.
func Ident(v string) string { return `"` + strings.ReplaceAll(v, `"`, `""`) + `"` }

// Fill replaces the placeholders in sql with values from row.
func Fill(sql string, row Row) (string, error) {
	return scan(sql, true, func(name, mod string) (string, error) {
		v, null, err := row.lookup(name)
		if err != nil {
			return "", err
		}
		switch mod {
		case "", "literal":
			if null {
				return "NULL", nil
			}
			return Literal(v), nil
		case "ident":
			if null || v == "" {
				return "", fmt.Errorf("{%s:ident}: the value is empty or NULL, so it cannot be used as a name", name)
			}
			return Ident(v), nil
		}
		return "", fmt.Errorf("{%s:%s}: unknown kind %q (use {%s} for a value or {%s:ident} for a name)", name, mod, mod, name, name)
	})
}

// Text fills placeholders as plain text, for titles ("Tables of {role}").
// Unknown names are left as they are.
func Text(s string, row Row) string {
	out, _ := scan(s, false, func(name, mod string) (string, error) {
		v, null, err := row.lookup(name)
		if err != nil {
			return "{" + name + "}", nil
		}
		if null {
			return "NULL", nil
		}
		return v, nil
	})
	return out
}

// Names lists the placeholders used in sql, in order (each once).
func Names(sql string) []string {
	var names []string
	seen := map[string]bool{}
	scan(sql, true, func(name, mod string) (string, error) {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
		return "", nil
	})
	return names
}

func isNameStart(c byte) bool { return c == '_' || (c|0x20) >= 'a' && (c|0x20) <= 'z' }
func isNameChar(c byte) bool  { return isNameStart(c) || c >= '0' && c <= '9' || c == '$' }

// scan copies s, calling repl for every {name} or {name:mod}. With sqlAware,
// literals, quoted identifiers, comments and dollar quotes are copied as they are.
func scan(s string, sqlAware bool, repl func(name, mod string) (string, error)) (string, error) {
	var b strings.Builder
	n := len(s)
	for i := 0; i < n; {
		c := s[i]
		if sqlAware {
			switch {
			case c == '-' && i+1 < n && s[i+1] == '-':
				j := strings.IndexByte(s[i:], '\n')
				if j < 0 {
					j = n - i
				}
				b.WriteString(s[i : i+j])
				i += j
				continue
			case c == '/' && i+1 < n && s[i+1] == '*':
				j, depth := i, 0
				for j < n {
					if s[j] == '/' && j+1 < n && s[j+1] == '*' {
						depth++
						j += 2
						continue
					}
					if s[j] == '*' && j+1 < n && s[j+1] == '/' {
						depth--
						j += 2
						if depth == 0 {
							break
						}
						continue
					}
					j++
				}
				b.WriteString(s[i:j])
				i = j
				continue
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
						j++
						break
					}
					j++
				}
				b.WriteString(s[i:j])
				i = j
				continue
			case c == '$' && (i == 0 || !isNameChar(s[i-1])):
				j := i + 1
				for j < n && isNameChar(s[j]) && s[j] != '$' {
					j++
				}
				if j < n && s[j] == '$' {
					tag := s[i : j+1]
					end := strings.Index(s[j+1:], tag)
					stop := n
					if end >= 0 {
						stop = j + 1 + end + len(tag)
					}
					b.WriteString(s[i:stop])
					i = stop
					continue
				}
			}
		}
		if c == '{' && i+1 < n && isNameStart(s[i+1]) {
			j := i + 1
			for j < n && isNameChar(s[j]) {
				j++
			}
			name, mod := s[i+1:j], ""
			if j < n && s[j] == ':' {
				k := j + 1
				for k < n && isNameChar(s[k]) {
					k++
				}
				mod = strings.ToLower(s[j+1 : k])
				j = k
			}
			if j < n && s[j] == '}' {
				v, err := repl(name, mod)
				if err != nil {
					return "", err
				}
				b.WriteString(v)
				i = j + 1
				continue
			}
		}
		b.WriteByte(c)
		i++
	}
	return b.String(), nil
}
