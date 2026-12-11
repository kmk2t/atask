package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// Moving a 0.x database (user_version 1 to 4) to the current format. This
// file is the only place that knows the 0.x tables.

// OldData is everything a 0.x database holds that is moved. Missing values
// (NULL) are empty strings and 0.
type OldData struct {
	Version int
	Todos   []OldTodo
	Entries []OldEntry
	Threads []OldThread
	Tickets []OldTicket
}

// OldTodo is one row of todos.
type OldTodo struct {
	ID         int64
	Title      string
	Status     string // open, done, cancelled, merged
	AddedOn    string // yyyy-MM-dd
	ClosedOn   string
	CloseNote  string
	MergedInto int64
	Owner      string
	Waiting    string
	Next       string
	Place      string
	Thread     string
	Refs       string // one per line
	Body       string
	Labels     string // one per line
	UpdatedAt  string
}

// OldEntry is one row of entries.
type OldEntry struct {
	ID          int64
	Thread      string
	Kind        string
	Title       string
	Body        string
	Status      string // none, open, resolved, closed
	ReplyTo     int64
	CreatedAt   string
	ResolvedAt  string
	ResolveNote string
}

// OldThread is one row of threads.
type OldThread struct {
	Name      string
	KeepOpen  string
	CreatedAt string
}

// OldTicket is one row of tickets with its series, blockers and gates.
type OldTicket struct {
	ID         int64
	Series     string
	Dir        string // of the series
	Repo       string // of the series
	SeriesTodo int64  // of the series
	Key        string
	Title      string
	Path       string
	Status     string // draft, ready, doing, review, done, cancelled
	Thread     string
	Issue      string
	Refs       string
	UpdatedAt  string
	Blockers   []OldTicketRef
	Gates      []OldGate
}

// OldTicketRef names a ticket.
type OldTicketRef struct {
	Series string
	Key    string
}

// OldGate is one row of ticket_gates.
type OldGate struct {
	Kind  string
	Text  string
	Ref   string
	MetAt string
}

// oldTables are dropped after the move, children first.
var oldTables = []string{"ticket_gates", "ticket_deps", "tickets", "series", "todos", "entries", "threads", "events"}

// ReadOld reads a 0.x database through a read-only connection, in one read
// transaction. It changes nothing. A database of another version yields a
// *VersionError.
func ReadOld(ctx context.Context, path string) (OldData, error) {
	db, err := sql.Open("sqlite", "file:"+uriEscaper.Replace(path)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return OldData{}, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return OldData{}, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return OldData{}, err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	return readOld(ctx, conn)
}

func readOld(ctx context.Context, q querier) (OldData, error) {
	var old OldData
	if err := q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&old.Version); err != nil {
		return old, err
	}
	if v := (&VersionError{Version: old.Version}); !v.ZeroX() {
		return old, v
	}
	has := func(query string, args ...any) (bool, error) {
		var n int
		err := q.QueryRowContext(ctx, query, args...).Scan(&n)
		return n > 0, err
	}
	hasTable := func(name string) (bool, error) {
		return has(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name)
	}
	// each scans one row into old
	read := func(query string, scan func(*sql.Rows) error) error {
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}

	err := read(`SELECT name, COALESCE(keep_open, ''), created_at FROM threads ORDER BY name`, func(r *sql.Rows) error {
		old.Threads = append(old.Threads, OldThread{})
		p := &old.Threads[len(old.Threads)-1]
		return r.Scan(&p.Name, &p.KeepOpen, &p.CreatedAt)
	})
	if err != nil {
		return old, fmt.Errorf("read threads: %w", err)
	}
	err = read(`SELECT id, thread, kind, title, body, status, COALESCE(reply_to, 0), created_at,
 COALESCE(resolved_at, ''), COALESCE(resolve_note, '') FROM entries ORDER BY id`, func(r *sql.Rows) error {
		old.Entries = append(old.Entries, OldEntry{})
		p := &old.Entries[len(old.Entries)-1]
		return r.Scan(&p.ID, &p.Thread, &p.Kind, &p.Title, &p.Body, &p.Status, &p.ReplyTo, &p.CreatedAt,
			&p.ResolvedAt, &p.ResolveNote)
	})
	if err != nil {
		return old, fmt.Errorf("read entries: %w", err)
	}

	// todos came with version 2, their labels with version 4.
	if ok, err := hasTable("todos"); err != nil {
		return old, err
	} else if ok {
		labels := "''"
		if ok, err := has(`SELECT COUNT(*) FROM pragma_table_info('todos') WHERE name = 'labels'`); err != nil {
			return old, err
		} else if ok {
			labels = "COALESCE(labels, '')"
		}
		err = read(`SELECT id, title, status, added_on, COALESCE(closed_on, ''), COALESCE(close_note, ''),
 COALESCE(merged_into, 0), COALESCE(owner, ''), COALESCE(waiting, ''), COALESCE(next, ''), COALESCE(place, ''),
 COALESCE(thread, ''), COALESCE(refs, ''), COALESCE(body, ''), `+labels+`, updated_at FROM todos ORDER BY id`,
			func(r *sql.Rows) error {
				old.Todos = append(old.Todos, OldTodo{})
				p := &old.Todos[len(old.Todos)-1]
				return r.Scan(&p.ID, &p.Title, &p.Status, &p.AddedOn, &p.ClosedOn, &p.CloseNote, &p.MergedInto,
					&p.Owner, &p.Waiting, &p.Next, &p.Place, &p.Thread, &p.Refs, &p.Body, &p.Labels, &p.UpdatedAt)
			})
		if err != nil {
			return old, fmt.Errorf("read todos: %w", err)
		}
	}

	// tickets came with version 3.
	if ok, err := hasTable("tickets"); err != nil {
		return old, err
	} else if ok {
		byID := map[int64]int{}
		err = read(`SELECT t.id, t.series, s.dir, COALESCE(s.repo, ''), COALESCE(s.todo_id, 0), t.key, t.title, t.path,
 t.status, COALESCE(t.thread, ''), COALESCE(t.issue, ''), COALESCE(t.refs, ''), t.updated_at
 FROM tickets t JOIN series s ON s.name = t.series ORDER BY t.id`, func(r *sql.Rows) error {
			old.Tickets = append(old.Tickets, OldTicket{})
			p := &old.Tickets[len(old.Tickets)-1]
			if err := r.Scan(&p.ID, &p.Series, &p.Dir, &p.Repo, &p.SeriesTodo, &p.Key, &p.Title, &p.Path,
				&p.Status, &p.Thread, &p.Issue, &p.Refs, &p.UpdatedAt); err != nil {
				return err
			}
			byID[p.ID] = len(old.Tickets) - 1
			return nil
		})
		if err != nil {
			return old, fmt.Errorf("read tickets: %w", err)
		}
		err = read(`SELECT d.ticket, b.series, b.key FROM ticket_deps d JOIN tickets b ON b.id = d.blocker
 ORDER BY d.ticket, b.id`, func(r *sql.Rows) error {
			var ticket int64
			var ref OldTicketRef
			if err := r.Scan(&ticket, &ref.Series, &ref.Key); err != nil {
				return err
			}
			if i, ok := byID[ticket]; ok {
				old.Tickets[i].Blockers = append(old.Tickets[i].Blockers, ref)
			}
			return nil
		})
		if err != nil {
			return old, fmt.Errorf("read ticket_deps: %w", err)
		}
		err = read(`SELECT ticket, kind, text, COALESCE(ref, ''), COALESCE(met_at, '') FROM ticket_gates ORDER BY id`,
			func(r *sql.Rows) error {
				var ticket int64
				var g OldGate
				if err := r.Scan(&ticket, &g.Kind, &g.Text, &g.Ref, &g.MetAt); err != nil {
					return err
				}
				if i, ok := byID[ticket]; ok {
					old.Tickets[i].Gates = append(old.Tickets[i].Gates, g)
				}
				return nil
			})
		if err != nil {
			return old, fmt.Errorf("read ticket_gates: %w", err)
		}
	}
	return old, nil
}

// MigrateV5 moves the 0.x database at path to the current format. In one
// transaction it reads the 0.x tables, writes what build makes of them into
// items and comments, drops the 0.x tables and sets user_version. Any failure
// rolls the whole transaction back. It makes no copy of the file (the daily
// copy and atask backup are there for that). It reports false, and changes
// nothing, when the database is already in the current format.
func MigrateV5(ctx context.Context, path string, build func(OldData) ([]Item, []Comment, error)) (bool, error) {
	if _, err := os.Stat(path); err != nil {
		return false, err
	}
	// No foreign_keys pragma: the 0.x tables refer to each other and are dropped together.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return false, err
	}
	defer db.Close()
	s := &Store{db: db}
	v, err := s.Version(ctx)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", path, err)
	}
	if v == SchemaVersion {
		return false, nil
	}
	if ve := (&VersionError{Version: v}); !ve.ZeroX() {
		return false, ve
	}
	errCurrent := errors.New("already current")
	err = s.Write(ctx, func(tx *Tx) error {
		// Under the write lock: another process may have moved it meanwhile.
		old, err := readOld(tx.ctx, tx.conn)
		var ve *VersionError
		if errors.As(err, &ve) && ve.Version == SchemaVersion {
			return errCurrent
		}
		if err != nil {
			return err
		}
		items, comments, err := build(old)
		if err != nil {
			return err
		}
		if _, err := tx.exec(schema); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
		for _, it := range items {
			if _, err := tx.InsertItem(it); err != nil {
				return fmt.Errorf("item %d: %w", it.ID, err)
			}
		}
		for _, c := range comments {
			if _, err := tx.InsertComment(c); err != nil {
				return fmt.Errorf("comment on item %d: %w", c.ItemID, err)
			}
		}
		for _, name := range oldTables {
			if _, err := tx.exec("DROP TABLE IF EXISTS " + name); err != nil {
				return fmt.Errorf("drop %s: %w", name, err)
			}
		}
		_, err = tx.exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion))
		return err
	})
	if errors.Is(err, errCurrent) {
		return false, nil
	}
	return err == nil, err
}
