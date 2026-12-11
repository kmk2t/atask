package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// oldTemp writes a 0.x (version 4) database with one thread, two entries
// and one todo, and returns its path.
func oldTemp(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "schema-0x.sql"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile(`(?m)^-- version \d+\n`).Split(string(text), -1)[1:]
	path := filepath.Join(t.TempDir(), "atask.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(strings.Join(blocks, "\n") + `
INSERT INTO threads (name, created_at) VALUES ('demo', '2026-01-01T00:00:00+09:00');
INSERT INTO entries (thread, kind, title, status, author, created_at) VALUES
  ('demo', 'start', 'one', 'none', 'worker', '2026-01-01T00:00:00+09:00'),
  ('demo', 'request', 'two', 'open', 'worker', '2026-01-01T00:01:00+09:00');
INSERT INTO todos (title, added_on, updated_at) VALUES ('a todo', '2026-01-01', '2026-01-01T00:00:00+09:00');
PRAGMA user_version = 4;`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func itemsOf(old OldData) ([]Item, []Comment) {
	at := "2026-01-01T00:00:00+09:00"
	var items []Item
	for _, e := range old.Entries {
		items = append(items, Item{ID: e.ID + 10, Title: e.Title, Status: "done", CreatedAt: at, UpdatedAt: at})
	}
	return items, []Comment{{ItemID: 11, Author: "x", Body: "note", CreatedAt: at}}
}

func TestMigrateV5(t *testing.T) {
	ctx := context.Background()
	path := oldTemp(t)
	moved, err := MigrateV5(ctx, path, func(old OldData) ([]Item, []Comment, error) {
		if old.Version != 4 || len(old.Entries) != 2 || len(old.Todos) != 1 || len(old.Threads) != 1 {
			t.Errorf("old = %+v", old)
		}
		items, comments := itemsOf(old)
		return items, comments, nil
	})
	if err != nil || !moved {
		t.Fatalf("MigrateV5 = %v, %v", moved, err)
	}
	if files := dirFiles(t, path); files != "atask.db" {
		t.Fatalf("files next to the database: %s (no copy is made)", files)
	}
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List(ctx, Filter{ByID: true})
	if err != nil || len(list) != 2 || list[0].ID != 11 || list[1].ID != 12 {
		t.Fatalf("items = %+v, %v", list, err)
	}
	if cs, err := s.Comments(ctx, 11); err != nil || len(cs) != 1 || cs[0].Body != "note" {
		t.Fatalf("comments = %+v, %v", cs, err)
	}
	var tables int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil || tables != 3 {
		t.Fatalf("%d tables left, %v", tables, err)
	}

	// Already current: nothing happens, and build is not called.

	moved, err = MigrateV5(ctx, path, func(OldData) ([]Item, []Comment, error) {
		t.Error("build was called for a current database")
		return nil, nil, nil
	})
	if err != nil || moved {
		t.Fatalf("second MigrateV5 = %v, %v", moved, err)
	}
	if files := dirFiles(t, path); files != "atask.db" {
		t.Fatalf("files next to the database: %s", files)
	}
}

// TestMigrateV5RollsBack: when anything fails on the way, the database is
// the 0.x one it was.
func TestMigrateV5RollsBack(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	cases := map[string]func(OldData) ([]Item, []Comment, error){
		"build fails": func(OldData) ([]Item, []Comment, error) { return nil, nil, boom },
		"the second item cannot be written": func(old OldData) ([]Item, []Comment, error) {
			items, comments := itemsOf(old)
			items[1].ID = items[0].ID
			return items, comments, nil
		},
		"an item has no status": func(old OldData) ([]Item, []Comment, error) {
			items, comments := itemsOf(old)
			items[1].Status = ""
			return items, comments, nil
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			path := oldTemp(t)
			moved, err := MigrateV5(ctx, path, build)
			if err == nil || moved {
				t.Fatalf("MigrateV5 = %v, %v", moved, err)
			}
			old, err := ReadOld(ctx, path)
			if err != nil || old.Version != 4 || len(old.Entries) != 2 || len(old.Todos) != 1 {
				t.Fatalf("after the failure: %+v, %v", old, err)
			}
			if v, tables, err := FileVersion(ctx, path); err != nil || v != 4 || tables != 8 {
				t.Fatalf("after the failure: version %d, %d tables, %v", v, tables, err)
			}
			var ve *VersionError
			if _, err := Open(ctx, path); !errors.As(err, &ve) || !ve.Old() {
				t.Fatalf("Open = %v", err)
			}
		})
	}
}

func TestReadOldRefusesOtherVersions(t *testing.T) {
	_, path := openTemp(t)
	var ve *VersionError
	if _, err := ReadOld(context.Background(), path); !errors.As(err, &ve) || ve.Version != SchemaVersion {
		t.Fatalf("ReadOld of a current database = %v", err)
	}
}
