package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"kitandbard/internal/reqid"
)

const repeatEvery = time.Minute

// failureLog reports failed statements of one database file with the request or job that ran
// them. It sits under database/sql, so every query is covered without each caller logging.
// The logger arrives after opening; failures before that are returned to main.
type failureLog struct {
	store  string
	logger atomic.Pointer[slog.Logger]
	mu     sync.Mutex
	last   map[string]time.Time // by operation, for background work
}

func newFailureLog(path string) *failureLog {
	return &failureLog{store: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), last: make(map[string]time.Time)}
}

// record logs err unless it is part of normal work: a caller that went away, a connection
// database/sql will replace, or a constraint the caller turns into its own answer. SQLite's
// messages name tables and columns, never values.
func (f *failureLog) record(ctx context.Context, op string, err error) {
	logger := f.logger.Load()
	if logger == nil || err == nil || errors.Is(err, driver.ErrBadConn) ||
		errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	var failed *sqlite.Error
	if errors.As(err, &failed) && failed.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
		return
	}
	if reqid.From(ctx) == "" && f.repeated(op, time.Now()) {
		return
	}
	logger.WarnContext(ctx, "storage operation failed", "op", op, "store", f.store, "error", err)
}

// repeated limits background work to one entry a minute per operation. Savers retry every two
// seconds, and repeats would push the first failure out of a rotated log.
func (f *failureLog) repeated(op string, now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if last, ok := f.last[op]; ok && now.Sub(last) < repeatEvery {
		return true
	}
	f.last[op] = now
	return false
}

// operation is the sqlc query name, or "query" for the few statements without one.
func operation(query string) string {
	if rest, ok := strings.CutPrefix(query, "-- name: "); ok {
		name, _, _ := strings.Cut(rest, " ")
		return name
	}
	return "query"
}

func openTraced(uri string, failures *failureLog) (*sql.DB, error) {
	base, err := sqlite.NewConnector(uri)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(tracedConnector{Connector: base, failures: failures}), nil
}

type tracedConnector struct {
	driver.Connector
	failures *failureLog
}

func (c tracedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		c.failures.record(ctx, "connect", err)
		return nil, err
	}
	statements, ok := conn.(statements)
	session, also := conn.(session)
	if !ok || !also {
		return nil, errors.Join(errors.New("SQLite driver lacks context support"), conn.Close())
	}
	return &tracedConn{statements: statements, session: session, failures: c.failures}, nil
}

// statements and session are what database/sql uses of a connection. Both are checked when
// connecting, so a driver update cannot silently drop one.
type statements interface {
	driver.ConnPrepareContext
	driver.ConnBeginTx
	driver.ExecerContext
	driver.QueryerContext
}

type session interface {
	driver.Conn
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

type tracedConn struct {
	statements
	session
	failures *failureLog
}

func (c *tracedConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	result, err := c.statements.ExecContext(ctx, query, args)
	c.failures.record(ctx, operation(query), err)
	return result, err
}

func (c *tracedConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.statements.QueryContext(ctx, query, args)
	c.failures.record(ctx, operation(query), err)
	return rows, err
}

func (c *tracedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	stmt, err := c.statements.PrepareContext(ctx, query)
	c.failures.record(ctx, operation(query), err)
	return stmt, err
}

func (c *tracedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.statements.BeginTx(ctx, opts)
	if err != nil {
		c.failures.record(ctx, "begin", err)
		return nil, err
	}
	return tracedTx{Tx: tx, failed: func(err error) { c.failures.record(ctx, "commit", err) }}, nil
}

type tracedTx struct {
	driver.Tx
	failed func(error)
}

func (t tracedTx) Commit() error {
	err := t.Tx.Commit()
	t.failed(err)
	return err
}
