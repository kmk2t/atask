package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// Moving a database of an earlier 1.x schema (5 to 7) to the current one:
// items is built again with the current definition and the rows are copied.
//
//	5 → 6  items.status takes any status (not only the five built-in ones);
//	       label_names is created
//	6 → 7  items.report is added (empty)
//	7 → 8  items.due and items.links are added (empty)

// upgradeCols are the columns that schema 5 to 7 all have in items.
const upgradeCols = `id, title, body, status, assignee, priority, labels, thread, created_at, updated_at, closed_at`

func colsOf(v int) string {
	if v >= 7 {
		return upgradeCols + ", report"
	}
	return upgradeCols
}

// UpgradeSummary is what a database of schema 5 to 7 holds.
type UpgradeSummary struct {
	From     int // the schema version before
	Items    int
	Comments int
	Statuses map[string]int
}

// upgradable reports whether Upgrade moves a database of version v.
func upgradable(v int) bool { return v >= 5 && v < SchemaVersion }

// ReadUpgrade reads what Upgrade would move, without changing the file.
func ReadUpgrade(ctx context.Context, path string) (UpgradeSummary, error) {
	db, err := sql.Open("sqlite", "file:"+uriEscaper.Replace(path)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return UpgradeSummary{}, err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return UpgradeSummary{}, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return UpgradeSummary{}, err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	return readUpgrade(ctx, conn)
}

func readUpgrade(ctx context.Context, q querier) (UpgradeSummary, error) {
	sum := UpgradeSummary{Statuses: map[string]int{}}
	if err := q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&sum.From); err != nil {
		return sum, err
	}
	if !upgradable(sum.From) {
		return sum, &VersionError{Version: sum.From}
	}
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM comments").Scan(&sum.Comments); err != nil {
		return sum, err
	}
	counts, err := statusCounts(ctx, q)
	if err != nil {
		return sum, err
	}
	for st, n := range counts {
		sum.Statuses[st] = n
		sum.Items += n
	}
	return sum, nil
}

// Upgrade moves a database of schema 5 to 7 to the current schema in one
// transaction. It makes no copy of the file (the daily copy and atask backup
// are there for that). It reports false when the database is already current.
func Upgrade(ctx context.Context, path string) (UpgradeSummary, bool, error) {
	if _, err := os.Stat(path); err != nil {
		return UpgradeSummary{}, false, err
	}
	// No foreign_keys pragma: items is dropped and built again while
	// comments refers to it (SQLite's procedure for changing a table).
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return UpgradeSummary{}, false, err
	}
	defer db.Close()
	s := &Store{db: db}
	v, err := s.Version(ctx)
	if err != nil {
		return UpgradeSummary{}, false, fmt.Errorf("open %s: %w", path, err)
	}
	if v == SchemaVersion {
		return UpgradeSummary{}, false, nil
	}
	if !upgradable(v) {
		return UpgradeSummary{}, false, &VersionError{Version: v}
	}
	errCurrent := errors.New("already current")
	var sum UpgradeSummary
	err = s.Write(ctx, func(tx *Tx) error {
		sum, err = readUpgrade(tx.ctx, tx.conn)
		var ve *VersionError
		if errors.As(err, &ve) && ve.Version == SchemaVersion {
			return errCurrent
		}
		if err != nil {
			return err
		}
		steps := []string{
			fmt.Sprintf(schemaItems, "items_new"),
			`INSERT INTO items_new (` + colsOf(sum.From) + `) SELECT ` + colsOf(sum.From) + ` FROM items`,
			`DROP TABLE items`,
			`ALTER TABLE items_new RENAME TO items`,
			schemaItemIndexes,
		}
		if sum.From == 5 {
			steps = append(steps, schemaLabelNames)
		}
		for _, q := range steps {
			if _, err := tx.exec(q); err != nil {
				return fmt.Errorf("move items: %w", err)
			}
		}
		after, err := readCounts(tx)
		if err != nil {
			return err
		}
		if after.Items != sum.Items || after.Comments != sum.Comments {
			return fmt.Errorf("move items: %d items and %d comments before, %d and %d after",
				sum.Items, sum.Comments, after.Items, after.Comments)
		}
		var broken int
		if err := tx.queryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil {
			return err
		}
		if broken > 0 {
			return fmt.Errorf("move items: %d comments refer to no item", broken)
		}
		_, err = tx.exec(fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion))
		return err
	})
	if errors.Is(err, errCurrent) {
		return UpgradeSummary{}, false, nil
	}
	return sum, err == nil, err
}

func readCounts(tx *Tx) (UpgradeSummary, error) {
	var sum UpgradeSummary
	if err := tx.queryRow(`SELECT COUNT(*) FROM items`).Scan(&sum.Items); err != nil {
		return sum, err
	}
	err := tx.queryRow(`SELECT COUNT(*) FROM comments`).Scan(&sum.Comments)
	return sum, err
}

func statusCounts(ctx context.Context, q querier) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT status, COUNT(*) FROM items GROUP BY status ORDER BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

func (s *Store) StatusCounts(ctx context.Context) (map[string]int, error) {
	return statusCounts(ctx, s.db)
}
