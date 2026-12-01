package sqlfmt

import "strings"

// SelectColumns guesses the result column names of a SELECT from its text,
// the way PostgreSQL names them: the alias, else the column name, else the
// function name (count(*) → count), else "?column?". It is a fallback for when
// the server cannot be asked. ok is false when it cannot tell (no SELECT, or a
// * whose columns are unknown).
func SelectColumns(sql string) (cols []string, ok bool) {
	toks := lex(sql)
	// the first SELECT outside parentheses (after WITH ... AS (...))
	depth, start := 0, -1
	for i, t := range toks {
		switch {
		case t.k == kOp && t.text == "(":
			depth++
		case t.k == kOp && t.text == ")":
			depth--
		case depth == 0 && t.is("SELECT"):
			start = i + 1
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		return nil, false
	}
	// DISTINCT, DISTINCT ON (...), ALL
	if start < len(toks) && toks[start].is("ALL") {
		start++
	}
	if start < len(toks) && toks[start].is("DISTINCT") {
		start++
		if start < len(toks) && toks[start].is("ON") {
			start++
			d := 0
			for ; start < len(toks); start++ {
				if toks[start].text == "(" {
					d++
				} else if toks[start].text == ")" {
					d--
					if d == 0 {
						start++
						break
					}
				}
			}
		}
	}
	// the select list: up to FROM, INTO, WHERE, ... at the top level
	var item []token
	depth = 0
	flush := func() bool {
		name, known := columnName(item)
		if !known {
			return false
		}
		cols = append(cols, name)
		item = nil
		return true
	}
	for _, t := range toks[start:] {
		if t.k == kComment {
			continue
		}
		if t.k == kOp && (t.text == "(" || t.text == "[") {
			depth++
		} else if t.k == kOp && (t.text == ")" || t.text == "]") {
			depth--
		}
		if depth == 0 && (t.text == ";" || t.is("FROM", "INTO", "WHERE", "GROUP", "HAVING", "WINDOW",
			"ORDER", "LIMIT", "OFFSET", "FETCH", "UNION", "INTERSECT", "EXCEPT", "FOR")) {
			break
		}
		if depth < 0 {
			break
		}
		if depth == 0 && t.k == kOp && t.text == "," {
			if !flush() {
				return nil, false
			}
			continue
		}
		item = append(item, t)
	}
	if len(item) > 0 && !flush() {
		return nil, false
	}
	return cols, len(cols) > 0
}

// columnName names one select item.
func columnName(item []token) (string, bool) {
	n := len(item)
	if n == 0 {
		return "", false
	}
	if last := item[n-1]; last.k == kOp && last.text == "*" && (n == 1 || item[n-2].text == ".") {
		return "", false // * or t.*: the columns are unknown
	}
	// expr AS name
	depth := 0
	for i, t := range item {
		if t.text == "(" || t.text == "[" {
			depth++
		} else if t.text == ")" || t.text == "]" {
			depth--
		} else if depth == 0 && t.is("AS") && i+1 < n {
			return ident(item[i+1]), true
		}
	}
	// expr name (an alias without AS)
	if n >= 2 {
		last, before := item[n-1], item[n-2]
		if (last.k == kWord && !keywords[upper(last)] || last.k == kQuoted) &&
			(before.k != kOp || before.text == ")" || before.text == "]") &&
			!(before.k == kWord && keywords[upper(before)]) {
			return ident(last), true
		}
	}
	// drop a trailing ::type
	for i, t := range item {
		if t.text == "::" {
			item = item[:i]
			break
		}
	}
	n = len(item)
	if n == 0 {
		return "?column?", true
	}
	first := item[0]
	switch {
	case n >= 2 && first.k == kWord && item[1].text == "(":
		return strings.ToLower(first.text), true // function call: count(*) → count
	case first.is("CASE"):
		return "case", true
	case first.is("ARRAY"):
		return "array", true
	}
	// a column, maybe qualified: t.col, "Schema"."t"."Col"
	if (item[n-1].k == kWord || item[n-1].k == kQuoted) && n%2 == 1 {
		for i := 1; i < n; i += 2 {
			if item[i].text != "." {
				return "?column?", true
			}
		}
		return ident(item[n-1]), true
	}
	return "?column?", true
}

// ident: a name as PostgreSQL stores it ("Mixed" keeps its case, others lowercase).
func ident(t token) string {
	if t.k == kQuoted {
		return strings.ReplaceAll(strings.Trim(t.text, `"`), `""`, `"`)
	}
	return strings.ToLower(t.text)
}

// HasParams reports whether the SQL uses $1-style parameters (outside
// strings, quoted names and comments), as statements sent by applications do.
func HasParams(sql string) bool {
	for _, t := range lex(sql) {
		if t.k == kParam && strings.HasPrefix(t.text, "$") {
			return true
		}
	}
	return false
}
