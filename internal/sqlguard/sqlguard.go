// Package sqlguard makes a quick, conservative guess whether SQL only reads or
// may change something. QNibbler uses it to ask for confirmation before running
// anything that is not plainly a query. It is a safety net for mistakes, not a
// security boundary: the read-only session does the real protecting.
package sqlguard

import (
	"strings"
	"unicode"
)

// Kind of a statement or script.
type Kind int

const (
	Empty Kind = iota // nothing but whitespace and comments
	Read              // SELECT, WITH (without DML), SHOW, EXPLAIN, VALUES, TABLE
	Write             // anything else, or a read that calls a function with side effects
)

func (k Kind) String() string {
	switch k {
	case Empty:
		return "empty"
	case Read:
		return "read"
	default:
		return "write"
	}
}

// readStarts are first keywords of statements that only read.
var readStarts = map[string]bool{
	"SELECT": true, "WITH": true, "SHOW": true, "EXPLAIN": true,
	"VALUES": true, "TABLE": true,
}

// dmlWords inside a WITH or EXPLAIN make it a write.
var dmlWords = map[string]bool{
	"INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true,
	"TRUNCATE": true, "CREATE": true, "DROP": true, "ALTER": true,
}

// sideEffectFuncs change state even inside a SELECT (and some even in a
// read-only transaction, like terminating a backend).
var sideEffectFuncs = []string{
	"PG_TERMINATE_BACKEND", "PG_CANCEL_BACKEND", "PG_RELOAD_CONF",
	"PG_ROTATE_LOGFILE", "PG_DROP_REPLICATION_SLOT", "PG_CREATE_PHYSICAL_REPLICATION_SLOT",
	"PG_CREATE_LOGICAL_REPLICATION_SLOT", "PG_SWITCH_WAL", "PG_PROMOTE",
	"PG_STAT_RESET", "PG_STAT_STATEMENTS_RESET", "PG_ADVISORY_LOCK",
	"SETVAL", "NEXTVAL", "LO_UNLINK", "LO_IMPORT", "LO_EXPORT", "DBLINK_EXEC",
	"PG_FILE_WRITE", "PG_BACKUP_START", "PG_BACKUP_STOP", "SET_CONFIG",
}

// Classify returns the kind of a statement or of a whole script (the most
// dangerous statement counts).
func Classify(sql string) Kind {
	stmts := Split(sql)
	if len(stmts) == 0 {
		return Empty
	}
	kind := Read
	for _, s := range stmts {
		if classifyOne(s) == Write {
			kind = Write
		}
	}
	return kind
}

// Statements counts the statements in a script.
func Statements(sql string) int { return len(Split(sql)) }

// IsSingleRead: one statement that only reads (EXPLAIN can be put in front).
func IsSingleRead(sql string) bool {
	stmts := Split(sql)
	return len(stmts) == 1 && classifyOne(stmts[0]) == Read
}

func classifyOne(words []string) Kind {
	if len(words) == 0 {
		return Empty
	}
	first := words[0]
	if !readStarts[first] {
		return Write
	}
	for i, w := range words {
		if dmlWords[w] {
			return Write
		}
		// SELECT ... INTO new_table creates a table (but not INSERT INTO, handled above)
		if w == "INTO" && first == "SELECT" {
			return Write
		}
		// (EXPLAIN ANALYZE really runs the statement; the DML check above covers that)
		for _, f := range sideEffectFuncs {
			if w == f {
				return Write
			}
		}
		// SELECT ... FOR UPDATE / FOR SHARE takes row locks
		if w == "FOR" && i+1 < len(words) && (words[i+1] == "UPDATE" || words[i+1] == "SHARE" || words[i+1] == "NO") {
			return Write
		}
	}
	return Read
}

// Split cuts a script into statements, each as a list of upper-case words.
// Comments, string literals, quoted identifiers and dollar-quoted bodies are
// skipped, so a ';' or a keyword inside them does not count.
func Split(sql string) [][]string {
	var stmts [][]string
	var cur []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			cur = append(cur, strings.ToUpper(word.String()))
			word.Reset()
		}
	}
	end := func() {
		flush()
		if len(cur) > 0 {
			stmts = append(stmts, cur)
			cur = nil
		}
	}
	r := []rune(sql)
	n := len(r)
	for i := 0; i < n; i++ {
		c := r[i]
		switch {
		case c == '-' && i+1 < n && r[i+1] == '-': // line comment
			flush()
			for i < n && r[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && r[i+1] == '*': // block comment (nests in PostgreSQL)
			flush()
			depth := 0
			for i < n {
				if r[i] == '/' && i+1 < n && r[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if r[i] == '*' && i+1 < n && r[i+1] == '/' {
					depth--
					i += 2
					if depth == 0 {
						break
					}
					continue
				}
				i++
			}
			i--
		case c == '\'' || c == '"': // string literal or quoted identifier ('' and "" escape)
			// E'...' strings allow backslash escapes; normal strings do not
			escapes := c == '\'' && strings.EqualFold(word.String(), "E")
			if escapes {
				word.Reset()
			}
			flush()
			q := c
			i++
			for i < n {
				if r[i] == q {
					if i+1 < n && r[i+1] == q {
						i += 2
						continue
					}
					break
				}
				if escapes && r[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			cur = append(cur, "''") // a literal still counts as a token
		case c == '$' && word.Len() == 0: // dollar quoting: $$...$$ or $tag$...$tag$
			j := i + 1
			for j < n && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_') {
				j++
			}
			if j < n && r[j] == '$' {
				tag := string(r[i : j+1])
				body := string(r[j+1:])
				k := strings.Index(body, tag)
				if k < 0 {
					i = n
				} else {
					i = j + 1 + len([]rune(body[:k])) + len([]rune(tag)) - 1
				}
				cur = append(cur, "''")
			} else {
				word.WriteRune(c) // a parameter like $1
			}
		case c == ';':
			end()
		case unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_':
			word.WriteRune(c)
		default:
			flush()
		}
	}
	end()
	return stmts
}

// TrimTrailingSemicolons removes ';' and whitespace at the end (for EXPLAIN).
func TrimTrailingSemicolons(sql string) string {
	return strings.TrimRight(strings.TrimSpace(sql), "; \t\r\n")
}
