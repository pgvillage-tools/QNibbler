// Package pg is QNibbler's connection to PostgreSQL. It uses pgconn, the
// low-level part of pgx, with the simple query protocol: every value comes
// back as the text PostgreSQL itself prints (as in psql), so numerics,
// intervals, arrays and timestamps need no conversion, and a script with
// several statements works.
package pg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"QNibbler/internal/resultset"
)

// Params are the connection details. An empty field is left to libpq's usual
// defaults: the PG* environment variables, and for the password the password
// file (~/.pgpass, or PGPASSFILE).
type Params struct {
	Host, Port, User, Password, Database, SSLMode string
	StatementTimeout                              time.Duration
	ReadOnly                                      bool
	AppName                                       string
}

// SSLModes in the order the connection form shows them.
var SSLModes = []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"}

func quote(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `'`, `\'`)
	return "'" + v + "'"
}

// DSN is the keyword=value connection string; values are quoted, so spaces and
// quotes in a password are fine.
func (p Params) DSN() string { return p.dsn(false) }

// Redacted is the DSN with the password masked, for showing and in reports.
func (p Params) Redacted() string { return p.dsn(true) }

func (p Params) dsn(redact bool) string {
	var parts []string
	add := func(k, v string) {
		if v != "" {
			parts = append(parts, k+"="+quote(v))
		}
	}
	add("host", p.Host)
	add("port", p.Port)
	add("user", p.User)
	if redact && p.Password != "" {
		parts = append(parts, "password=********")
	} else {
		add("password", p.Password)
	}
	add("dbname", p.Database)
	add("sslmode", p.SSLMode)
	app := p.AppName
	if app == "" {
		app = "QNibbler"
	}
	add("application_name", app)
	add("connect_timeout", "15")
	return strings.Join(parts, " ")
}

// Resolved fills in what the usual defaults give for the empty fields: the
// PG* environment variables, a service file (PGSERVICE), the local socket and
// the operating system user. The password is not filled in.
func (p Params) Resolved() (Params, error) {
	cfg, err := pgconn.ParseConfig(p.DSN())
	if err != nil {
		return p, fmt.Errorf("connection settings: %w", err)
	}
	if cfg == nil {
		return p, nil
	}
	r := p
	r.Host, r.User, r.Database = cfg.Host, cfg.User, cfg.Database
	if cfg.Port != 0 {
		r.Port = strconv.Itoa(int(cfg.Port))
	}
	return r, nil
}

// Label is a short name: user@host:port/database.
func (p Params) Label() string {
	host := p.Host
	if host == "" {
		host = "localhost"
	}
	port := p.Port
	if port == "" {
		port = "5432"
	}
	s := host + ":" + port + "/" + p.Database
	if p.User != "" {
		s = p.User + "@" + s
	}
	return s
}

// ErrNotConnected is returned when there is no open connection.
var ErrNotConnected = errors.New("not connected to a database")

// Querier runs SQL; *Session implements it (and the tests fake it).
type Querier interface {
	Run(ctx context.Context, sql string, maxRows int) (*resultset.Result, error)
}

// Session is one open connection. Run is serialised; Cancel may be called
// from another goroutine while a statement runs.
type Session struct {
	mu       sync.Mutex     // held while a statement runs
	conn     *pgconn.PgConn // set once in Connect
	params   Params
	readOnly atomic.Bool // not under mu: the GUI reads it while a statement runs
	version  string
}

// Connect opens a session. Statement timeout and read-only mode are sent as
// startup settings, so they are in force from the first statement.
func Connect(ctx context.Context, p Params) (*Session, error) {
	cfg, err := pgconn.ParseConfig(p.DSN())
	if err != nil {
		return nil, fmt.Errorf("connection settings: %w", err)
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	if p.StatementTimeout > 0 {
		cfg.RuntimeParams["statement_timeout"] = strconv.FormatInt(p.StatementTimeout.Milliseconds(), 10)
	}
	if p.ReadOnly {
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
	}
	conn, err := pgconn.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, ExplainError(err)
	}
	s := &Session{conn: conn, params: p, version: conn.ParameterStatus("server_version")}
	s.readOnly.Store(p.ReadOnly)
	return s, nil
}

// Params returns the connection details (with the password).
func (s *Session) Params() Params { return s.params }

// ServerVersion is the version string the server reported, e.g. "17.2".
func (s *Session) ServerVersion() string { return s.version }

// ReadOnly reports the session's mode.
func (s *Session) ReadOnly() bool { return s.readOnly.Load() }

// Alive: false once the connection is closed or broken.
func (s *Session) Alive() bool { return s != nil && s.conn != nil && !s.conn.IsClosed() }

// Run executes SQL (one statement or a script) and returns the last result
// that has columns, or else the last result. At most maxRows rows are kept
// (0 = all); the rest are counted.
func (s *Session) Run(ctx context.Context, sql string, maxRows int) (*resultset.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Alive() {
		return nil, ErrNotConnected
	}
	start := time.Now()
	mrr := s.conn.Exec(ctx, sql)
	var final *resultset.Result
	var tags []string
	for mrr.NextResult() {
		rr := mrr.ResultReader()
		res := &resultset.Result{}
		var oids []uint32
		for _, fd := range rr.FieldDescriptions() {
			res.Columns = append(res.Columns, fd.Name)
			oids = append(oids, fd.DataTypeOID)
			res.Kinds = append(res.Kinds, kindOf(fd.DataTypeOID))
		}
		for rr.NextRow() {
			if maxRows > 0 && len(res.Rows) >= maxRows {
				res.TotalRows++
				continue
			}
			vals := rr.Values() // only valid until the next row: copy
			cells := make([]*string, len(vals))
			for i, v := range vals {
				if v != nil {
					t := cellText(oids[i], v)
					cells[i] = &t
				}
			}
			res.AddRow(cells)
		}
		tag, err := rr.Close()
		if err != nil {
			_ = mrr.Close()
			return nil, ExplainError(err)
		}
		res.Tag = tag.String()
		tags = append(tags, res.Tag)
		if res.HasColumns() || final == nil || !final.HasColumns() {
			final = res
		}
	}
	if err := mrr.Close(); err != nil {
		return nil, ExplainError(err)
	}
	if final == nil {
		final = &resultset.Result{}
	}
	if len(tags) > 1 {
		final.Tag = strings.Join(tags, ", ")
	}
	final.Duration = time.Since(start)
	return final, nil
}

// ErrBusy: the session is running a statement.
var ErrBusy = errors.New("the session is busy")

// Columns asks the server for the result columns of a statement without
// running it (the statement is only parsed and planned, as for a prepared
// statement). It does not wait for a running statement: then ErrBusy.
func (s *Session) Columns(ctx context.Context, sql string) ([]string, []resultset.Kind, error) {
	if !s.Alive() {
		return nil, nil, ErrNotConnected
	}
	if !s.mu.TryLock() {
		return nil, nil, ErrBusy
	}
	defer s.mu.Unlock()
	sd, err := s.conn.Prepare(ctx, "", sql, nil)
	if err != nil {
		return nil, nil, ExplainError(err)
	}
	cols := make([]string, len(sd.Fields))
	kinds := make([]resultset.Kind, len(sd.Fields))
	for i, f := range sd.Fields {
		cols[i], kinds[i] = f.Name, kindOf(f.DataTypeOID)
	}
	return cols, kinds, nil
}

// Cancel asks the server to stop the running statement. The connection stays
// usable; Run returns a "canceling statement due to user request" error.
func (s *Session) Cancel(ctx context.Context) error {
	if !s.Alive() {
		return ErrNotConnected
	}
	return s.conn.CancelRequest(ctx)
}

// SetReadOnly switches the session between read-only and writable. It applies
// to the next transaction.
func (s *Session) SetReadOnly(ctx context.Context, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	if _, err := s.Run(ctx, "SET default_transaction_read_only = "+v, 0); err != nil {
		return err
	}
	s.readOnly.Store(on)
	return nil
}

// Close ends the session.
func (s *Session) Close(ctx context.Context) error {
	if s == nil || s.conn == nil {
		return nil
	}
	return s.conn.Close(ctx)
}

// PostgreSQL type OIDs that are shown differently from their text form.
const (
	oidBool      = 16
	oidBoolArray = 1000
)

// kindOf: the kind of value a column of this type holds, for the exports.
func kindOf(oid uint32) resultset.Kind {
	switch oid {
	case 20, 21, 23, 26, 700, 701, 1700: // int8, int2, int4, oid, float4, float8, numeric
		return resultset.KindNumber
	case oidBool:
		return resultset.KindBool
	}
	return resultset.KindText
}

// cellText turns a value in PostgreSQL's text format into what the grid,
// CSV and report show: booleans as true/false instead of t/f (also inside a
// boolean array); everything else exactly as PostgreSQL prints it.
func cellText(oid uint32, v []byte) string {
	switch oid {
	case oidBool:
		switch string(v) {
		case "t":
			return "true"
		case "f":
			return "false"
		}
	case oidBoolArray:
		s := []byte(string(v))
		out := make([]byte, 0, len(s)+8)
		for i := 0; i < len(s); i++ {
			c := s[i]
			atStart := i == 0 || s[i-1] == '{' || s[i-1] == ','
			atEnd := i+1 == len(s) || s[i+1] == ',' || s[i+1] == '}'
			if atStart && atEnd && c == 't' {
				out = append(out, "true"...)
			} else if atStart && atEnd && c == 'f' {
				out = append(out, "false"...)
			} else {
				out = append(out, c)
			}
		}
		return string(out)
	}
	return string(v)
}

// Error is a server error, formatted the way psql shows it.
type Error struct {
	Code, Message, Detail, Hint string
	Position                    int
	Severity                    string
}

func (e *Error) Error() string {
	sev := e.Severity
	if sev == "" {
		sev = "ERROR"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s (SQLSTATE %s)", sev, e.Message, e.Code)
	if e.Position > 0 {
		fmt.Fprintf(&b, "\nat character %d", e.Position)
	}
	if e.Detail != "" {
		b.WriteString("\nDETAIL: " + e.Detail)
	}
	if e.Hint != "" {
		b.WriteString("\nHINT: " + e.Hint)
	}
	return b.String()
}

// Friendly hints for the errors people run into most in QNibbler.
var hints = map[string]string{
	"25006": "QNibbler is in read-only mode. Untick Read-only (top right) to allow changes.",
	"57014": "The statement was stopped: cancelled, or it ran into the statement timeout (Settings).",
	"42501": "The connected user lacks the privilege for this. Some views need superuser or a pg_monitor / pg_read_all_stats membership.",
	"42P01": "The table or view does not exist here. Is an extension (e.g. pg_stat_statements) missing, or is this the wrong database?",
	"28P01": "Wrong password. Leave the password empty to use the password file (~/.pgpass).",
}

// ExplainError turns a pgconn error into an *Error with a hint; other errors are returned as they are.
func ExplainError(err error) error {
	if err == nil {
		return nil
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		e := &Error{Code: pe.Code, Message: pe.Message, Detail: pe.Detail, Hint: pe.Hint,
			Position: int(pe.Position), Severity: pe.Severity}
		if h, ok := hints[pe.Code]; ok && e.Hint == "" {
			e.Hint = h
		}
		return e
	}
	return err
}

// Code gives the SQLSTATE of an error, or "".
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}
