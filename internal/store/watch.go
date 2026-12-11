package store

import (
	"context"
	"database/sql"
	"sync"
)

// Watcher tells when the database changed. It keeps one connection of its
// own, because SQLite counts PRAGMA data_version per connection: the number
// moves when any other connection (of this process or another) commits.
type Watcher struct {
	mu   sync.Mutex
	conn *sql.Conn
}

// Watch returns a Watcher. Close it when done.
func (s *Store) Watch(ctx context.Context) (*Watcher, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return &Watcher{conn: conn}, nil
}

// Version returns a number that differs from the last one when the database
// was changed in between. It is one small PRAGMA: cheap enough to poll.
func (w *Watcher) Version(ctx context.Context) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var v int64
	err := w.conn.QueryRowContext(ctx, "PRAGMA data_version").Scan(&v)
	return v, err
}

// Close gives the connection back.
func (w *Watcher) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn.Close()
}
