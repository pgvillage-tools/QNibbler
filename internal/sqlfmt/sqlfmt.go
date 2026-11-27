// Package sqlfmt lays out SQL readably without changing it. Only whitespace
// and the case of SQL keywords change; strings, quoted names, dollar-quoted
// bodies, comments, identifiers, numbers and the order of everything stay as
// they are. Format checks this itself: when the result is not the same query
// token for token, it returns an error and the original stays.
package sqlfmt

import (
	"errors"
	"strings"
	"unicode"
)

type kind int

const (
	kWord    kind = iota // identifier or keyword
	kQuoted              // "quoted identifier"
	kString              // 'string', E'string', $tag$body$tag$
	kNumber              // 42, 3.14, 1e10
	kComment             // -- line or /* block */
	kOp                  // operator or punctuation
	kParam               // $1
)

type token struct {
	k    kind
	text string
	line bool // a -- comment (must end the line)
}

func isWordStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isWordChar(r rune) bool  { return isWordStart(r) || unicode.IsDigit(r) || r == '$' }

// placeholderEnd returns the index after the "}" of a {name} or {name:mod}
// placeholder starting at r[i], or 0 when there is none.
func placeholderEnd(r []rune, i int) int {
	j := i + 1
	for j < len(r) && isWordChar(r[j]) && r[j] != '$' {
		j++
	}
	if j < len(r) && r[j] == ':' {
		j++
		for j < len(r) && isWordChar(r[j]) && r[j] != '$' {
			j++
		}
	}
	if j < len(r) && r[j] == '}' {
		return j + 1
	}
	return 0
}

// opChars can make up multi-character operators (PostgreSQL's rule).
const opChars = "+-*/<>=~!@#%^&|`?"

func lex(sql string) []token {
	r := []rune(sql)
	n := len(r)
	var out []token
	for i := 0; i < n; {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '-' && i+1 < n && r[i+1] == '-':
			j := i
			for j < n && r[j] != '\n' {
				j++
			}
			out = append(out, token{k: kComment, text: strings.TrimRight(string(r[i:j]), " \t\r"), line: true})
			i = j
		case c == '/' && i+1 < n && r[i+1] == '*':
			j, depth := i, 0
			for j < n {
				if r[j] == '/' && j+1 < n && r[j+1] == '*' {
					depth++
					j += 2
					continue
				}
				if r[j] == '*' && j+1 < n && r[j+1] == '/' {
					depth--
					j += 2
					if depth == 0 {
						break
					}
					continue
				}
				j++
			}
			out = append(out, token{k: kComment, text: string(r[i:j])})
			i = j
		case c == '\'' || ((c == 'e' || c == 'E') && i+1 < n && r[i+1] == '\''):
			start := i
			escapes := c != '\''
			if escapes {
				i++
			}
			j := i + 1
			for j < n {
				if escapes && r[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if r[j] == '\'' {
					if j+1 < n && r[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			out = append(out, token{k: kString, text: string(r[start:j])})
			i = j
		case c == '"':
			j := i + 1
			for j < n {
				if r[j] == '"' {
					if j+1 < n && r[j+1] == '"' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			out = append(out, token{k: kQuoted, text: string(r[i:j])})
			i = j
		case c == '$':
			j := i + 1
			for j < n && unicode.IsDigit(r[j]) {
				j++
			}
			if j > i+1 && (j == n || !isWordChar(r[j])) {
				out = append(out, token{k: kParam, text: string(r[i:j])})
				i = j
				break
			}
			j = i + 1
			for j < n && isWordChar(r[j]) && r[j] != '$' {
				j++
			}
			if j < n && r[j] == '$' {
				tag := string(r[i : j+1])
				rest := string(r[j+1:])
				k := strings.Index(rest, tag)
				end := n
				if k >= 0 {
					end = j + 1 + len([]rune(rest[:k])) + len([]rune(tag))
				}
				out = append(out, token{k: kString, text: string(r[i:end])})
				i = end
				break
			}
			out = append(out, token{k: kOp, text: "$"})
			i++
		case isWordStart(c):
			j := i
			for j < n && isWordChar(r[j]) {
				j++
			}
			out = append(out, token{k: kWord, text: string(r[i:j])})
			i = j
		case unicode.IsDigit(c) || (c == '.' && i+1 < n && unicode.IsDigit(r[i+1])):
			j := i
			for j < n && (unicode.IsDigit(r[j]) || r[j] == '.' || r[j] == '_' ||
				((r[j] == 'e' || r[j] == 'E') && j+1 < n && (unicode.IsDigit(r[j+1]) || r[j+1] == '-' || r[j+1] == '+')) ||
				((r[j] == '-' || r[j] == '+') && j > i && (r[j-1] == 'e' || r[j-1] == 'E'))) {
				j++
			}
			out = append(out, token{k: kNumber, text: string(r[i:j])})
			i = j
		case c == '{' && i+1 < n && isWordStart(r[i+1]) && placeholderEnd(r, i) > 0:
			// a QNibbler detail placeholder: {col} or {col:ident}
			j := placeholderEnd(r, i)
			out = append(out, token{k: kParam, text: string(r[i:j])})
			i = j
		case c == ':' && i+1 < n && r[i+1] == ':':
			out = append(out, token{k: kOp, text: "::"})
			i += 2
		case strings.ContainsRune(opChars, c):
			j := i
			for j < n && strings.ContainsRune(opChars, r[j]) {
				// "--" or "/*" inside an operator starts a comment
				if j > i && ((r[j] == '-' && j+1 < n && r[j+1] == '-') || (r[j] == '/' && j+1 < n && r[j+1] == '*')) {
					break
				}
				j++
			}
			// PostgreSQL: a multi-character operator ends in + or - only when
			// it contains one of ~ ! @ # % ^ & | ` ? (so "<>-2" is "<>" "-2").
			if !strings.ContainsAny(string(r[i:j]), "~!@#%^&|`?") {
				for j > i+1 && (r[j-1] == '+' || r[j-1] == '-') {
					j--
				}
			}
			out = append(out, token{k: kOp, text: string(r[i:j])})
			i = j
		default:
			out = append(out, token{k: kOp, text: string(c)})
			i++
		}
	}
	return out
}

// keywords are written in capitals. Only words that are SQL keywords in any
// position are listed; column names that happen to be keywords elsewhere
// (name, type, value, ...) are left as they are.
var keywords = setOf(`SELECT FROM WHERE AND OR NOT NULL IS IN AS ON JOIN LEFT RIGHT INNER OUTER FULL CROSS
NATURAL USING GROUP BY ORDER HAVING LIMIT OFFSET FETCH UNION ALL DISTINCT INTERSECT EXCEPT
WITH RECURSIVE CASE WHEN THEN ELSE END BETWEEN LIKE ILIKE SIMILAR EXISTS ANY SOME ASC DESC NULLS FIRST LAST
TRUE FALSE INTERVAL CAST OVER PARTITION FILTER WITHIN WINDOW LATERAL VALUES INSERT INTO UPDATE SET DELETE
RETURNING EXPLAIN ANALYZE VERBOSE COSTS BUFFERS SHOW TABLE ARRAY COALESCE NULLIF GREATEST LEAST EXTRACT
COLLATE ESCAPE ISNULL NOTNULL DEFAULT FOR SHARE NOWAIT SKIP LOCKED OF MATERIALIZED`)

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

func upper(t token) string { return strings.ToUpper(t.text) }

func (t token) is(words ...string) bool {
	if t.k != kWord {
		return false
	}
	u := upper(t)
	for _, w := range words {
		if u == w {
			return true
		}
	}
	return false
}

// clauses start a new line at the indent of their level.
var clauses = setOf(`SELECT FROM WHERE HAVING LIMIT OFFSET FETCH UNION INTERSECT EXCEPT WITH VALUES
RETURNING WINDOW SET`)

// spaceBeforeParen: keywords followed by "(" with a space (a function call has none).
var spaceBeforeParen = setOf(`IN AS AND OR NOT ON EXISTS ANY SOME ALL VALUES OVER FILTER WITHIN USING FROM
JOIN WHERE SELECT THEN ELSE WHEN BETWEEN CASE INTO TABLE LATERAL RETURNING WITH UNION INTERSECT EXCEPT
MATERIALIZED BY HAVING SET`)

// ErrChanged: formatting would change the query (a safety net; it should never happen).
var ErrChanged = errors.New("formatting would change the query, so the SQL was left as it is")

// Format lays out SQL. The result is checked to be the same query.
func Format(sql string) (string, error) {
	toks := lex(sql)
	if len(toks) == 0 {
		return sql, nil
	}
	out := render(toks)
	if !Same(sql, out) {
		return sql, ErrChanged
	}
	return out, nil
}

// Same reports whether two SQL texts are the same query: equal tokens,
// ignoring whitespace and the case of words outside quotes.
func Same(a, b string) bool {
	ta, tb := lex(a), lex(b)
	if len(ta) != len(tb) {
		return false
	}
	for i := range ta {
		x, y := ta[i], tb[i]
		if x.k != y.k {
			return false
		}
		if x.k == kWord {
			if !strings.EqualFold(x.text, y.text) {
				return false
			}
		} else if x.text != y.text {
			return false
		}
	}
	return true
}

const indentUnit = "    "

// level is one parenthesis level of the output.
type level struct {
	indent    int  // indent of clauses at this level
	sub       bool // a subquery: its ")" goes on its own line
	clause    string
	between   bool  // inside BETWEEN ... AND: the next AND stays on the line
	selectCol int   // column where SELECT items line up
	cases     []int // start column of each open CASE (-1: kept on one line)
}

func render(toks []token) string {
	var b strings.Builder
	col := 0 // current column (runes), for lining up SELECT items
	write := func(s string) {
		b.WriteString(s)
		if i := strings.LastIndexByte(s, '\n'); i >= 0 {
			col = len([]rune(s[i+1:]))
		} else {
			col += len([]rune(s))
		}
	}
	atLineStart := true
	toCol := func(c int) {
		write("\n" + strings.Repeat(" ", c))
		atLineStart = true
	}
	newline := func(indent int) {
		if !atLineStart {
			write("\n")
		}
		write(strings.Repeat(indentUnit, indent))
		atLineStart = true
	}
	stack := []level{{}}
	top := func() *level { return &stack[len(stack)-1] }
	var prev token
	havePrev := false

	for i, t := range toks {
		lv := top()
		u := upper(t)
		var next token
		if i+1 < len(toks) {
			next = toks[i+1]
		}

		// LEFT(...) and RIGHT(...) are the string functions, not joins.
		fn := t.is("LEFT", "RIGHT") && next.k == kOp && next.text == "("
		// Inside ordinary parentheses (function arguments, FILTER, OVER, IN
		// lists, parenthesized joins) everything stays on one line.
		flat := len(stack) > 1 && !lv.sub

		// --- line breaks before the token
		switch {
		case flat || fn:
		case t.is("WHEN", "ELSE") && len(lv.cases) > 0 && lv.cases[len(lv.cases)-1] >= 0:
			toCol(lv.cases[len(lv.cases)-1] + len(indentUnit))
		case t.is("END") && len(lv.cases) > 0:
			if c := lv.cases[len(lv.cases)-1]; c >= 0 {
				toCol(c)
			}
		case t.k == kWord && clauses[u] && !(u == "SET" && lv.clause != "UPDATE"):
			if !(u == "SELECT" && havePrev && prev.k == kOp && prev.text == "(") {
				newline(lv.indent)
			}
		case t.is("GROUP", "ORDER") && next.is("BY"):
			newline(lv.indent)
		case t.is("INSERT", "UPDATE", "DELETE") && (!havePrev || prev.text == ";" || prev.is("AS") || (prev.k == kOp && prev.text == "(")):
			if havePrev && prev.text != "(" {
				newline(lv.indent)
			}
		case t.is("JOIN"):
			if !(havePrev && prev.is("LEFT", "RIGHT", "FULL", "INNER", "CROSS", "OUTER", "NATURAL")) {
				newline(lv.indent)
			}
		case t.is("LEFT", "RIGHT", "FULL", "INNER", "CROSS", "NATURAL") && joinFollows(toks, i):
			if !(havePrev && prev.is("NATURAL")) {
				newline(lv.indent)
			}
		case t.is("AND", "OR") && (lv.clause == "WHERE" || lv.clause == "HAVING" || lv.clause == "ON"):
			if lv.between && u == "AND" {
				lv.between = false
			} else {
				newline(lv.indent + 1)
			}
		case t.k == kOp && t.text == ")" && lv.sub && len(stack) > 1:
			newline(stack[len(stack)-2].indent + 1)
		}

		// --- space before the token
		if !atLineStart && havePrev && needSpace(prev, t, toks, i) {
			write(" ")
		}

		startCol := col

		// --- the token
		text := t.text
		if t.k == kWord && keywords[u] && !fn {
			text = u
		}
		write(text)
		atLineStart = false

		// --- state after the token
		switch {
		case t.k == kComment && t.line:
			newline(lv.indent)
		case t.is("CASE"):
			if flat {
				startCol = -1
			}
			lv.cases = append(lv.cases, startCol)
		case t.is("END") && len(lv.cases) > 0:
			lv.cases = lv.cases[:len(lv.cases)-1]
		case fn:
		case flat && !(t.k == kOp && (t.text == "(" || t.text == ")")):
		case t.k == kWord && (clauses[u] || u == "GROUP" || u == "ORDER"):
			lv.clause = u
			if u == "SELECT" {
				lv.selectCol = col + 1
			}
		case t.is("UPDATE") && (lv.clause == "" || lv.clause == "WITH"):
			lv.clause = "UPDATE"
		case t.is("ON") && lv.clause == "FROM":
			lv.clause = "ON"
		case t.is("JOIN"):
			lv.clause = "FROM"
		case t.is("BETWEEN"):
			lv.between = true
		case t.k == kOp && t.text == "(":
			sub := next.is("SELECT", "WITH", "VALUES") && !(havePrev && prev.is("VALUES"))
			ind := lv.indent
			if sub {
				ind = lv.indent + 2
				newline(ind)
			}
			stack = append(stack, level{indent: ind, sub: sub})
		case t.k == kOp && t.text == ")":
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case t.k == kOp && t.text == ",":
			if lv.clause == "SELECT" {
				write("\n" + strings.Repeat(" ", lv.selectCol))
				atLineStart = true
			}
		case t.k == kOp && t.text == ";":
			stack = []level{{}}
			if i+1 < len(toks) {
				write("\n\n")
				atLineStart = true
			}
		}
		prev, havePrev = t, true
	}
	return strings.TrimRight(b.String(), " \n") + trailingNewline(toks)
}

func trailingNewline(toks []token) string {
	if len(toks) > 0 && toks[len(toks)-1].line {
		return "\n"
	}
	return ""
}

// joinFollows: LEFT/RIGHT/... starts a join (LEFT JOIN, LEFT OUTER JOIN).
func joinFollows(toks []token, i int) bool {
	for j := i + 1; j < len(toks) && j <= i+2; j++ {
		if toks[j].is("JOIN") {
			return true
		}
		if !toks[j].is("OUTER") {
			return false
		}
	}
	return false
}

func needSpace(prev, t token, toks []token, i int) bool {
	p, c := prev.text, t.text
	switch {
	case prev.k == kComment:
		return true
	case c == "," || c == ";" || c == ")" || c == "]" || c == "." || c == "::" || p == "." || p == "::" || p == "(" || p == "[":
		return false
	case c == "[":
		return false
	case c == "(":
		if prev.is("LEFT", "RIGHT") {
			return false
		}
		if prev.k == kWord {
			return spaceBeforeParen[upper(prev)] || (keywords[upper(prev)] && !isFunctionKeyword(upper(prev)))
		}
		return prev.k == kOp && p != ")" && p != "]"
	case prev.k == kOp && (p == "-" || p == "+") && unary(toks, i-1):
		return false
	}
	return true
}

// isFunctionKeyword: keywords written like functions, without a space: count(…) is not
// a keyword, but COALESCE(…), CAST(…) and friends are.
func isFunctionKeyword(u string) bool {
	switch u {
	case "COALESCE", "NULLIF", "GREATEST", "LEAST", "CAST", "EXTRACT", "ARRAY":
		return true
	}
	return false
}

// unary: the + or - at toks[i] is a sign, not an operator.
func unary(toks []token, i int) bool {
	if i == 0 {
		return true
	}
	p := toks[i-1]
	if p.k == kOp && p.text != ")" && p.text != "]" {
		return true
	}
	return p.k == kWord && keywords[upper(p)] && !p.is("NULL", "TRUE", "FALSE", "END")
}
