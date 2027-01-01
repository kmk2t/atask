package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const v5Data = `
INSERT INTO items (id, title, status, labels, thread, created_at, updated_at, closed_at) VALUES
  (3, 'three', 'open', 'backlog', 'demo', '2026-01-01T00:00:00+09:00', '2026-01-01T00:00:00+09:00', NULL),
  (7, 'seven', 'done', '', 'demo', '2026-01-01T00:00:00+09:00', '2026-01-02T00:00:00+09:00', '2026-01-02T00:00:00+09:00'),
  (1001, 'question', 'waiting', 'question', 'demo', '2026-01-03T00:00:00+09:00', '2026-01-03T00:00:00+09:00', NULL);
INSERT INTO comments (item_id, author, body, created_at) VALUES
  (7, 'human', 'shipped', '2026-01-02T00:00:00+09:00'),
  (1001, 'worker', 'more', '2026-01-03T00:00:00+09:00');
`

func v5Temp(t *testing.T, data string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "schema-v5.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "atask.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(text) + data + "\nPRAGMA user_version = 5;"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func dump(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var b strings.Builder
	for _, q := range []string{
		`SELECT ` + upgradeCols + ` FROM items ORDER BY id`,
		`SELECT id, item_id, author, body, created_at FROM comments ORDER BY id`,
		`SELECT name || ' ON ' || tbl_name FROM sqlite_master WHERE type = 'index' AND name NOT LIKE 'sqlite_%' ORDER BY name`,
	} {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for _, v := range vals {
				if bs, ok := v.([]byte); ok {
					v = string(bs)
				}
				fmt.Fprintf(&b, "%v|", v)
			}
			b.WriteString("\n")
		}
		rows.Close()
	}
	return b.String()
}

func TestReadUpgradeChangesNothing(t *testing.T) {
	ctx := context.Background()
	path := v5Temp(t, v5Data)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := ReadUpgrade(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	want := UpgradeSummary{From: 5, Items: 3, Comments: 2, Statuses: map[string]int{"open": 1, "done": 1, "waiting": 1}}
	if !reflect.DeepEqual(sum, want) {
		t.Fatalf("ReadUpgrade = %+v, want %+v", sum, want)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("ReadUpgrade changed the file")
	}
	var ve *VersionError
	if _, err := Open(ctx, path); !errors.As(err, &ve) || !ve.Old() || ve.ZeroX() || ve.Version != 5 {
		t.Fatalf("Open of a version 5 database = %v", err)
	}
	_, current := openTemp(t)
	if _, err := ReadUpgrade(ctx, current); !errors.As(err, &ve) || ve.Version != SchemaVersion {
		t.Fatalf("ReadUpgrade of a current database = %v", err)
	}
}

func TestUpgradeV5(t *testing.T) {
	ctx := context.Background()
	path := v5Temp(t, v5Data)
	before := dump(t, path)
	sum, moved, err := Upgrade(ctx, path)
	if err != nil || !moved || sum.Items != 3 || sum.Comments != 2 {
		t.Fatalf("Upgrade = %+v, %v, %v", sum, moved, err)
	}
	if files := dirFiles(t, path); files != "atask.db" {
		t.Fatalf("files next to the database: %s (no copy is made)", files)
	}
	if v, tables, err := FileVersion(ctx, path); err != nil || v != SchemaVersion || tables != 3 {
		t.Fatalf("after: version %d, %d tables, %v", v, tables, err)
	}
	if after := dump(t, path); after != before {
		t.Fatalf("items or comments changed:\nbefore\n%s\nafter\n%s", before, after)
	}

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got, want string
	if err := s.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE name = 'items'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	fresh, _ := openTemp(t)
	if err := fresh.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE name = 'items'`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if strings.Replace(got, `"items"`, "items", 1) != want {
		t.Fatalf("items after the move:\n%s\nwant\n%s", got, want)
	}
	err = s.Write(ctx, func(tx *Tx) error {
		_, err := tx.InsertItem(Item{Title: "later", Status: "backlog", CreatedAt: "t", UpdatedAt: "t"})
		return err
	})
	if err != nil {
		t.Fatalf("status backlog: %v", err)
	}
	if err := s.Write(ctx, func(tx *Tx) error {
		_, err := tx.InsertItem(Item{Title: "x", Status: "", CreatedAt: "t", UpdatedAt: "t"})
		return err
	}); err == nil {
		t.Fatal("inserted an item without a status")
	}
	if err := s.Write(ctx, func(tx *Tx) error {
		_, err := tx.InsertComment(Comment{ItemID: 99, Author: "a", Body: "b", CreatedAt: "t"})
		return err
	}); err == nil {
		t.Error("inserted a comment on an item that does not exist")
	}
	if counts, err := s.StatusCounts(ctx); err != nil || counts["backlog"] != 1 || counts["open"] != 1 {
		t.Fatalf("StatusCounts = %v, %v", counts, err)
	}

	if _, moved, err := Upgrade(ctx, path); err != nil || moved {
		t.Fatalf("second Upgrade = %v, %v", moved, err)
	}
	if files := dirFiles(t, path); files != "atask.db" {
		t.Fatalf("files next to the database: %s", files)
	}
}

func TestUpgradeRollsBack(t *testing.T) {
	ctx := context.Background()
	path := v5Temp(t, v5Data+`INSERT INTO comments (item_id, author, body, created_at) VALUES (99, 'x', 'lost', 't');`)
	before := dump(t, path)
	if _, moved, err := Upgrade(ctx, path); err == nil || moved {
		t.Fatalf("Upgrade = %v, %v", moved, err)
	}
	if v, tables, err := FileVersion(ctx, path); err != nil || v != 5 || tables != 2 {
		t.Fatalf("after the failure: version %d, %d tables, %v", v, tables, err)
	}
	if after := dump(t, path); after != before {
		t.Fatalf("the database changed:\n%s", after)
	}
}

// v6Temp makes a database of schema 6: the current one without the columns
// items got later, with label_names holding one name.
func v6Temp(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "atask.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + data + `
INSERT INTO label_names VALUES ('web', 'repo', 'the web site', 'manager', 't');
ALTER TABLE items DROP COLUMN report;
ALTER TABLE items DROP COLUMN due;
ALTER TABLE items DROP COLUMN links;
PRAGMA user_version = 6;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUpgradeV6(t *testing.T) {
	ctx := context.Background()
	path := v6Temp(t, v5Data)
	before := dump(t, path)
	var ve *VersionError
	if _, err := Open(ctx, path); !errors.As(err, &ve) || !ve.Old() || ve.ZeroX() || ve.Version != 6 {
		t.Fatalf("Open of a version 6 database = %v", err)
	}
	if sum, err := ReadUpgrade(ctx, path); err != nil || sum.From != 6 || sum.Items != 3 || sum.Comments != 2 {
		t.Fatalf("ReadUpgrade = %+v, %v", sum, err)
	}
	sum, moved, err := Upgrade(ctx, path)
	if err != nil || !moved || sum.From != 6 || sum.Items != 3 || sum.Comments != 2 {
		t.Fatalf("Upgrade = %+v, %v, %v", sum, moved, err)
	}
	if files := dirFiles(t, path); files != "atask.db" {
		t.Fatalf("files next to the database: %s (no copy is made)", files)
	}
	if after := dump(t, path); after != before {
		t.Fatalf("items or comments changed:\nbefore\n%s\nafter\n%s", before, after)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got, want string
	if err := s.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE name = 'items'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	fresh, _ := openTemp(t)
	if err := fresh.db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE name = 'items'`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if strings.Replace(got, `"items"`, "items", 1) != want {
		t.Fatalf("items after the move:\n%s\nwant\n%s", got, want)
	}
	var names int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM label_names`).Scan(&names); err != nil || names != 1 {
		t.Fatalf("label_names: %d rows, %v", names, err)
	}
	it, err := s.Item(ctx, 7)
	if err != nil || it.Report != "" || it.Title != "seven" {
		t.Fatalf("item 7 = %+v, %v", it, err)
	}
}

func rowsOf(t *testing.T, path, query string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var out string
	if err := db.QueryRow(`SELECT COALESCE(group_concat(r, char(10)), '') FROM (` + query + `)`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestUpgradeV7(t *testing.T) {
	ctx := context.Background()
	text, err := os.ReadFile(filepath.Join("testdata", "schema-v7.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "atask.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(text) + v5Data + `
UPDATE items SET report = 'shipped it: https://example.com/pull/5' || char(10) || 'second line' WHERE id = 7;
INSERT INTO label_names VALUES ('web', 'repo', 'the web site', 'manager', 't');
PRAGMA user_version = 7;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	queries := []string{
		`SELECT json_array(` + upgradeCols + `, report) AS r FROM items ORDER BY id`,
		`SELECT json_array(id, item_id, author, body, created_at) AS r FROM comments ORDER BY id`,
		`SELECT json_array(name, grp, desc, created_by, created_at) AS r FROM label_names ORDER BY name`,
	}
	var before []string
	for _, q := range queries {
		before = append(before, rowsOf(t, path, q))
	}
	if !strings.Contains(before[0], "second line") {
		t.Fatalf("the test data has no report: %s", before[0])
	}

	var ve *VersionError
	if _, err := Open(ctx, path); !errors.As(err, &ve) || !ve.Old() || ve.ZeroX() || ve.Version != 7 {
		t.Fatalf("Open of a version 7 database = %v", err)
	}
	sum, moved, err := Upgrade(ctx, path)
	if err != nil || !moved || sum.From != 7 || sum.Items != 3 || sum.Comments != 2 {
		t.Fatalf("Upgrade = %+v, %v, %v", sum, moved, err)
	}
	for i, q := range queries {
		if after := rowsOf(t, path, q); after != before[i] {
			t.Errorf("%s changed:\nbefore\n%s\nafter\n%s", q, before[i], after)
		}
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	it, err := s.Item(ctx, 7)
	if err != nil || it.Due != "" || it.Links == nil || len(it.Links) != 0 {
		t.Fatalf("item 7 = %+v, %v", it, err)
	}
	var got, want string
	const itemsSQL = `SELECT replace(sql, '"items"', 'items') FROM sqlite_master WHERE name = 'items'`
	if err := s.db.QueryRowContext(ctx, itemsSQL).Scan(&got); err != nil {
		t.Fatal(err)
	}
	fresh, _ := openTemp(t)
	if err := fresh.db.QueryRowContext(ctx, itemsSQL).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("items after the move:\n%s\nwant\n%s", got, want)
	}
}

func TestUpgradeRefusesOtherVersions(t *testing.T) {
	var ve *VersionError
	if _, _, err := Upgrade(context.Background(), oldTemp(t)); !errors.As(err, &ve) || ve.Version != 4 {
		t.Fatalf("Upgrade of a 0.x database = %v", err)
	}
}

// dirFiles lists the files next to the database (the WAL files left out),
// to check that moving it makes no copy.
func dirFiles(t *testing.T, path string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if n := e.Name(); !strings.HasSuffix(n, "-wal") && !strings.HasSuffix(n, "-shm") {
			names = append(names, n)
		}
	}
	return strings.Join(names, ",")
}
