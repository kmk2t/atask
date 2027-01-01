// Package store owns the SQLite database: opening it, creating the schema and
// running transactions. All SQL lives in this package.
package store

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // database/sql driver "sqlite"
)

// SchemaVersion is the user_version of a database this version reads and
// writes. Versions 1 to 4 are the 0.x format (todos, entries, tickets …);
// 5 to 7 are moved by Upgrade.
const SchemaVersion = 8

const schemaItems = `
CREATE TABLE %s (
  id         INTEGER PRIMARY KEY,
  title      TEXT NOT NULL,
  body       TEXT NOT NULL DEFAULT '',
  status     TEXT NOT NULL DEFAULT 'open' CHECK (status <> ''),  -- built in or from [status] of config.toml
  assignee   TEXT NOT NULL DEFAULT '',
  priority   INTEGER NOT NULL DEFAULT 0 CHECK (priority >= 0),   -- 0: none
  labels     TEXT NOT NULL DEFAULT '',      -- sorted, unique, one per line
  thread     TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,                 -- local time, ISO 8601
  updated_at TEXT NOT NULL,
  closed_at  TEXT,
  report     TEXT NOT NULL DEFAULT '',      -- what was done, in words that can go outside
  due        TEXT NOT NULL DEFAULT '',      -- yyyy-MM-dd
  links      TEXT NOT NULL DEFAULT ''       -- one per line: the URL, then a space and the name if it has one
);`

const schemaItemIndexes = `
CREATE INDEX items_active ON items(status) WHERE status IN ('open','waiting','review');
CREATE INDEX items_thread ON items(thread, id) WHERE thread <> '';
`

const schemaLabelNames = `
CREATE TABLE label_names (
  name       TEXT PRIMARY KEY,
  grp        TEXT NOT NULL,
  desc       TEXT NOT NULL,
  created_by TEXT NOT NULL,
  created_at TEXT NOT NULL
);
`

var schema = fmt.Sprintf(schemaItems, "items") + schemaItemIndexes + `
CREATE TABLE comments (
  id         INTEGER PRIMARY KEY,
  item_id    INTEGER NOT NULL REFERENCES items(id),
  author     TEXT NOT NULL,                 -- role (manager / worker …)
  body       TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX comments_item ON comments(item_id, id);
` + schemaLabelNames

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// VersionError is returned by Open when the database has another schema
// version. Open changes nothing in that case.
type VersionError struct {
	Version int
}

func (e *VersionError) Old() bool { return e.Version >= 1 && e.Version < SchemaVersion }

func (e *VersionError) ZeroX() bool { return e.Version >= 1 && e.Version <= 4 }

func (e *VersionError) Error() string {
	switch {
	case e.ZeroX():
		return fmt.Sprintf("the database is in an old format (schema version %d); nothing was changed", e.Version)
	case e.Old():
		return fmt.Sprintf("the database is in an older format (schema version %d; this atask uses %d); nothing was changed",
			e.Version, SchemaVersion)
	case e.Version > SchemaVersion:
		return fmt.Sprintf("the database schema version %d is newer than this atask (%d)", e.Version, SchemaVersion)
	}
	return "the file is not an atask database (it has tables but no schema version)"
}

// Store is an open database.
type Store struct {
	db     *sql.DB
	denied error // set by DenyWrites: Write returns it
}

// DenyWrites makes every later Write return err without touching the
// database. Reads go on working.
func (s *Store) DenyWrites(err error) { s.denied = err }

// Open opens the database at path, creating it when the file does not exist
// or holds no tables. Every connection uses WAL, busy_timeout=5000 and
// foreign keys. A database of another schema version is not opened: Open
// returns a *VersionError and leaves the file as it is.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// The usual case costs one small read: the header already says "current".
	// Everything else (new, empty, old, or created but not checkpointed yet)
	// is looked at through a read-only connection first.
	if headerVersion(path) != SchemaVersion {
		if err := prepare(ctx, path); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path+
		"?_pragma=busy_timeout(5000)"+
		"&_pragma=foreign_keys(1)"+
		"&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	var v int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if v != SchemaVersion {
		db.Close()
		return nil, &VersionError{Version: v}
	}
	return s, nil
}

// headerVersion reads user_version from the file header (bytes 60–63)
// without opening the database. It returns 0 when the file cannot be read.
// The write-ahead log may hold a newer value, so only "current" is trusted.
func headerVersion(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var b [4]byte
	if _, err := f.ReadAt(b[:], 60); err != nil && !errors.Is(err, io.EOF) {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[:]))
}

func prepare(ctx context.Context, path string) error {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && st.Size() == 0) {
		return create(ctx, path)
	}
	if err != nil {
		return err
	}
	v, tables, err := FileVersion(ctx, path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	switch {
	case v == SchemaVersion:
		return nil
	case v == 0 && tables == 0:
		return create(ctx, path)
	}
	return &VersionError{Version: v}
}

// FileVersion reads user_version and the number of tables through a
// read-only connection, which never changes the database file.
func FileVersion(ctx context.Context, path string) (version, tables int, err error) {
	db, err := sql.Open("sqlite", "file:"+uriEscaper.Replace(path)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, 0, err
	}
	err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables)
	return version, tables, err
}

var uriEscaper = strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")

// create writes the schema into a new or empty database.
func create(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return err
	}
	defer db.Close()
	s := &Store{db: db}
	return s.Write(ctx, func(tx *Tx) error {
		// Under the write lock: another process may have created it meanwhile.
		var v, tables int
		if err := tx.queryRow("PRAGMA user_version").Scan(&v); err != nil {
			return err
		}
		if err := tx.queryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables); err != nil {
			return err
		}
		if v == SchemaVersion {
			return nil
		}
		if v != 0 || tables != 0 {
			return &VersionError{Version: v}
		}
		if _, err := tx.exec(schema); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
		// PRAGMA does not take bind parameters; the value is our own integer.
		_, err := tx.exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion))
		return err
	})
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Version returns the schema version of the open database.
func (s *Store) Version(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// Backup writes a consistent copy of the database to path with VACUUM INTO.
// path must not exist yet.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

// Tx is a write transaction started with BEGIN IMMEDIATE.
type Tx struct {
	conn *sql.Conn
	ctx  context.Context
}

// Write runs fn in a BEGIN IMMEDIATE transaction. The write lock is taken up
// front, so concurrent writers wait (busy_timeout) instead of failing with
// SQLITE_BUSY when upgrading a read lock.
func (s *Store) Write(ctx context.Context, fn func(*Tx) error) (err error) {
	if s.denied != nil {
		return s.denied
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			conn.ExecContext(context.Background(), "ROLLBACK")
			panic(p)
		}
		if err != nil {
			conn.ExecContext(context.Background(), "ROLLBACK")
			return
		}
		_, err = conn.ExecContext(ctx, "COMMIT")
	}()
	return fn(&Tx{conn: conn, ctx: ctx})
}

// Read runs fn in a read transaction (one snapshot of the database) that is
// always rolled back: what fn writes is never kept.
func (s *Store) Read(ctx context.Context, fn func(*Tx) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	return fn(&Tx{conn: conn, ctx: ctx})
}

func (t *Tx) exec(q string, args ...any) (sql.Result, error) {
	return t.conn.ExecContext(t.ctx, q, args...)
}

func (t *Tx) queryRow(q string, args ...any) *sql.Row {
	return t.conn.QueryRowContext(t.ctx, q, args...)
}

// querier is what reads need: the pool outside a transaction, the
// transaction's connection inside one.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}
