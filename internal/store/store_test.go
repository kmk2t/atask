package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "atask.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func TestOpenCreatesTheSchema(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	if v, err := s.Version(ctx); err != nil || v != SchemaVersion {
		t.Fatalf("version = %d, %v", v, err)
	}
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v", mode, err)
	}
	var fk, busy int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v", fk, err)
	}
	if err := s.db.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busy); err != nil || busy != 5000 {
		t.Fatalf("busy_timeout = %d, %v", busy, err)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	if got := strings.Join(tables, " "); got != "comments items label_names" {
		t.Fatalf("tables = %q", got)
	}
	// Opening again (also while the first connection is open) changes nothing.
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s2.Close()
	if v, tables, err := FileVersion(ctx, path); err != nil || v != SchemaVersion || tables != 3 {
		t.Fatalf("FileVersion = %d, %d, %v", v, tables, err)
	}
}

func TestOpenFillsAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "atask.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.Version(context.Background()); v != SchemaVersion {
		t.Fatalf("version = %d", v)
	}
}

// rawDB makes a database with one table and the given user_version, the way
// an older (or newer, or foreign) program would have left it.
func rawDB(t *testing.T, version int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "atask.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(`CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT NOT NULL);
INSERT INTO todos (title) VALUES ('kept'); PRAGMA user_version = %d;`, version)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenLeavesOtherVersionsAlone(t *testing.T) {
	cases := []struct {
		version int
		old     bool
		message string
	}{
		{1, true, "old format"}, {2, true, "old format"}, {3, true, "old format"}, {4, true, "old format"},
		{5, true, "older format (schema version 5; this atask uses 8)"},
		{6, true, "older format (schema version 6; this atask uses 8)"},
		{7, true, "older format (schema version 7; this atask uses 8)"},
		{9, false, "the database schema version 9 is newer than this atask (8)"},
		{0, false, "not an atask database"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("v%d", c.version), func(t *testing.T) {
			path := rawDB(t, c.version)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				s, err := Open(context.Background(), path)
				var ve *VersionError
				if !errors.As(err, &ve) {
					if s != nil {
						s.Close()
					}
					t.Fatalf("Open = %v, want a VersionError", err)
				}
				if ve.Version != c.version || ve.Old() != c.old || !strings.Contains(err.Error(), c.message) {
					t.Fatalf("error = %+v %q", ve, err)
				}
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatalf("the file changed (%d → %d bytes)", len(before), len(after))
			}
		})
	}
}

func TestWriteRollsBackOnError(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := s.Write(ctx, func(tx *Tx) error {
		if _, err := tx.InsertItem(Item{Title: "x", Status: "open", CreatedAt: "t", UpdatedAt: "t"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if list, err := s.List(ctx, Filter{}); err != nil || len(list) != 0 {
		t.Fatalf("items after rollback: %v, %v", list, err)
	}
	// The schema refuses what the design does not allow.
	for _, it := range []Item{
		{Title: "x", Status: "", CreatedAt: "t", UpdatedAt: "t"},
		{Title: "x", Status: "open", Priority: -1, CreatedAt: "t", UpdatedAt: "t"},
	} {
		if err := s.Write(ctx, func(tx *Tx) error { _, err := tx.InsertItem(it); return err }); err == nil {
			t.Errorf("inserted %+v", it)
		}
	}
	if err := s.Write(ctx, func(tx *Tx) error {
		_, err := tx.InsertComment(Comment{ItemID: 99, Author: "a", Body: "b", CreatedAt: "t"})
		return err
	}); err == nil {
		t.Error("inserted a comment on an item that does not exist")
	}
}

func ids(list []Item) string {
	var b []string
	for _, it := range list {
		b = append(b, fmt.Sprint(it.ID))
	}
	return strings.Join(b, " ")
}

func TestItemsListAndQueries(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	closed := "2026-01-03T00:00:00+09:00"
	items := []Item{
		{Title: "no priority, old", Status: "open", UpdatedAt: "2026-01-01T00:00:00+09:00"},                                                                       // 1
		{Title: "p2", Status: "open", Priority: 2, UpdatedAt: "2026-01-01T00:00:00+09:00", Assignee: "alice"},                                                     // 2
		{Title: "p1 Question", Body: "needle", Status: "waiting", Priority: 1, Labels: []string{"question"}, Thread: "a", UpdatedAt: "2026-01-02T00:00:00+09:00"}, // 3
		{Title: "no priority, new", Status: "open", UpdatedAt: "2026-01-04T00:00:00+09:00", Labels: []string{"docs", "question-like"}},                            // 4
		{Title: "done report", Status: "done", Labels: []string{"start"}, Thread: "a", UpdatedAt: closed, ClosedAt: &closed},                                      // 5
		{Title: "p2 newer", Status: "review", Priority: 2, Labels: []string{"done"}, Thread: "b", UpdatedAt: "2026-01-05T00:00:00+09:00"},                         // 6
		{Title: "keep", Status: "open", Labels: []string{"keep"}, Thread: "b", UpdatedAt: "2026-01-06T00:00:00+09:00"},                                            // 7
	}
	err := s.Write(ctx, func(tx *Tx) error {
		for _, it := range items {
			it.CreatedAt = it.UpdatedAt
			if _, err := tx.InsertItem(it); err != nil {
				return err
			}
		}
		_, err := tx.InsertComment(Comment{ItemID: 3, Author: "lead", Body: "first", CreatedAt: closed})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	cases := []struct {
		name string
		f    Filter
		want string
	}{
		{"priority (none last), then the most recently updated", Filter{}, "3 6 2 7 4 5 1"},
		{"by number", Filter{ByID: true}, "1 2 3 4 5 6 7"},
		{"statuses", Filter{Statuses: []string{"waiting", "review"}}, "3 6"},
		{"assignee", Filter{Assignee: str("alice")}, "2"},
		{"no assignee", Filter{Assignee: str(""), Statuses: []string{"waiting"}}, "3"},
		{"label is an exact match", Filter{Labels: []string{"question"}}, "3"},
		{"every label", Filter{Labels: []string{"docs", "question-like"}}, "4"},
		{"thread", Filter{Thread: str("a"), ByID: true}, "3 5"},
		{"since", Filter{Since: "2026-01-04"}, "6 7 4"},
		{"grep the title, ignoring case", Filter{Grep: "question"}, "3"},
		{"grep the description", Filter{Grep: "NEEDLE"}, "3"},
	}
	for _, c := range cases {
		list, err := s.List(ctx, c.f)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(list); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	it, err := s.Item(ctx, 5)
	if err != nil || it.ClosedAt == nil || *it.ClosedAt != closed || !it.HasLabel("start") || it.HasLabel("star") {
		t.Fatalf("item 5 = %+v, %v", it, err)
	}
	if it, _ := s.Item(ctx, 1); it.Labels == nil || len(it.Labels) != 0 || it.ClosedAt != nil {
		t.Fatalf("item 1 = %+v", it)
	}
	if _, err := s.Item(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Fatalf("item 99: %v", err)
	}
	if cs, err := s.Comments(ctx, 3); err != nil || len(cs) != 1 || cs[0].Author != "lead" {
		t.Fatalf("comments = %+v, %v", cs, err)
	}
	if cs, err := s.Comments(ctx, 1); err != nil || cs == nil || len(cs) != 0 {
		t.Fatalf("comments of 1 = %+v, %v", cs, err)
	}

	if last, err := s.LastItem(ctx, "b", "keep"); err != nil || last.ID != 6 {
		t.Fatalf("LastItem(b) = %+v, %v", last, err)
	}
	if _, err := s.LastItem(ctx, "nope", "keep"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("LastItem(nope): %v", err)
	}
	counts, err := s.LabelCounts(ctx, []string{"question", "done"})
	if err != nil || fmt.Sprint(counts) != "[{a 1} {b 1}]" {
		t.Fatalf("LabelCounts = %v, %v", counts, err)
	}
	if counts, err := s.LabelCounts(ctx, nil); err != nil || fmt.Sprint(counts) != "[{a 0} {b 0}]" {
		t.Fatalf("LabelCounts(none) = %v, %v", counts, err)
	}
	for thread, want := range map[string]string{"a": "1 true", "b": "1 true", "nope": "0 false", "": "0 false"} {
		n, exists, err := s.StatusCount(ctx, thread, "waiting", "review")
		if got := fmt.Sprint(n, exists); err != nil || got != want {
			t.Errorf("StatusCount(%q) = %s, %v; want %s", thread, got, err, want)
		}
	}
}

func TestBackupIsACompleteCopy(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	if err := s.Write(ctx, func(tx *Tx) error {
		_, err := tx.InsertItem(Item{Title: "x", Status: "open", CreatedAt: "t", UpdatedAt: "t"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(filepath.Dir(path), "copy.db")
	if err := s.Backup(ctx, copyPath); err != nil {
		t.Fatal(err)
	}
	c, err := Open(ctx, copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if list, err := c.List(ctx, Filter{}); err != nil || len(list) != 1 {
		t.Fatalf("copy has %v, %v", list, err)
	}
}
