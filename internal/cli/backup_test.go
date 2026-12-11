package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/store"
)

func backupNames(t *testing.T, h *harness) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.workspace(), "backups"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func itemCount(t *testing.T, path string) int {
	t.Helper()
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	list, err := st.List(context.Background(), store.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

// TestDailyBackup: the database is copied before the first write of each
// day, reads and refused writes do not copy, and 14 copies are kept.
func TestDailyBackup(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig("[policy.roles.worker]\ndeny = [\"add\"]\n")
	h.mustRun("ls")
	h.fails(4, map[string]string{"ATASK_ROLE": "worker"}, "add", "refused")
	if got := backupNames(t, h); got != nil {
		t.Fatalf("backups before the first write: %v", got)
	}
	h.mustRun("add", "one")
	h.mustRun("add", "two")
	h.mustRun("done", "1")
	if got := strings.Join(backupNames(t, h), " "); got != "atask-20260102.db" {
		t.Fatalf("backups = %q", got)
	}
	// The copy was made before the first write: it has no items.
	daily := filepath.Join(h.workspace(), "backups", "atask-20260102.db")
	if n := itemCount(t, daily); n != 0 {
		t.Fatalf("the daily copy has %d items, want 0", n)
	}
	// The next day's copy holds what was written the day before.
	h.clock = h.clock.Add(24 * time.Hour)
	h.mustRun("comment", "2", "next day")
	if n := itemCount(t, filepath.Join(h.workspace(), "backups", "atask-20260103.db")); n != 2 {
		t.Fatalf("the second daily copy has %d items, want 2", n)
	}
	// atask backup keeps its own name, and those copies are never removed.
	manual := strings.TrimSpace(h.mustRun("backup"))
	if want := "atask-" + h.clock.Format("20060102-150405") + ".db"; filepath.Base(manual) != want {
		t.Fatalf("backup printed %q", manual)
	}
	if n := itemCount(t, manual); n != 2 {
		t.Fatalf("the manual copy has %d items", n)
	}
	for day := 0; day < 20; day++ {
		h.clock = h.clock.Add(24 * time.Hour)
		h.mustRun("comment", "2", "another day")
	}
	names := backupNames(t, h)
	var dailies []string
	for _, n := range names {
		if dailyName.MatchString(n) {
			dailies = append(dailies, n)
		}
	}
	if len(dailies) != 14 || dailies[0] != "atask-20260110.db" || dailies[13] != "atask-20260123.db" {
		t.Fatalf("daily copies = %v", dailies)
	}
	if len(names) != 15 {
		t.Fatalf("backups = %v (want 14 daily copies and the manual one)", names)
	}
}

// TestDailyBackupFailureDoesNotStopTheWrite: when the copy cannot be made,
// the write still happens and a warning is printed.
func TestDailyBackupFailureDoesNotStopTheWrite(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	// A file where the directory should be.
	writeFile(t, filepath.Join(h.workspace(), "backups"), "in the way")
	out, errOut, code := h.run("", nil, "add", "still written")
	if code != 0 || out != "1\n" {
		t.Fatalf("add: exit %d, stdout %q", code, out)
	}
	if !strings.Contains(errOut, "warning: the daily backup failed") {
		t.Fatalf("stderr = %q", errOut)
	}
	if got := h.mustRun("ls"); !strings.Contains(got, "still written") {
		t.Fatalf("ls = %q", got)
	}
}

// oldSchema is a cut-down 0.x database: enough tables to look like one.
const oldSchema = `
CREATE TABLE threads (name TEXT PRIMARY KEY, cwd TEXT, keep_open TEXT, created_at TEXT NOT NULL);
CREATE TABLE entries (id INTEGER PRIMARY KEY, thread TEXT NOT NULL REFERENCES threads(name), kind TEXT NOT NULL,
  title TEXT NOT NULL, body TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, author TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', added_on TEXT NOT NULL, updated_at TEXT NOT NULL);
INSERT INTO threads VALUES ('demo', NULL, NULL, '2026-01-01T00:00:00+09:00');
INSERT INTO entries (thread, kind, title, status, author, created_at) VALUES ('demo', 'request', 'PR', 'open', 'worker', '2026-01-01T00:00:00+09:00');
INSERT INTO todos (title, added_on, updated_at) VALUES ('a todo', '2026-01-01', '2026-01-01T00:00:00+09:00');
`

func makeOldDB(t *testing.T, path string, version int) {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(oldSchema + fmt.Sprintf("PRAGMA user_version = %d;", version)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestOldDatabaseIsLeftAlone: a database in the 0.x format stops every
// command that needs it with exit code 3 and the pointer to `atask migrate`,
// and not one byte of the file changes.
func TestOldDatabaseIsLeftAlone(t *testing.T) {
	for version := 1; version <= 4; version++ {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			h := newHarness(t)
			if err := os.MkdirAll(h.workspace(), 0o755); err != nil {
				t.Fatal(err)
			}
			db := filepath.Join(h.workspace(), "atask.db")
			makeOldDB(t, db, version)
			before, err := os.ReadFile(db)
			if err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{
				{"ls"}, {"ls", "--all", "--format", "json"}, {"show", "1"}, {"add", "x"}, {"edit", "1", "-p", "1"},
				{"done", "1"}, {"resolve", "1", "--note", "x"}, {"cancel", "1", "-m", "x"}, {"reopen", "1"},
				{"comment", "1", "x"}, {"post", "start", "x", "--thread", "demo"}, {"keep-open", "x", "--thread", "demo"},
				{"awaiting", "demo"}, {"counts"}, {"open-count", "demo"}, {"keep", "demo"}, {"backup"}, {"init"},
			} {
				errOut := h.fails(3, nil, args...)
				if !strings.Contains(errOut, "0.x format") || !strings.Contains(errOut, "atask migrate") {
					t.Errorf("atask %s: stderr %q", strings.Join(args, " "), errOut)
				}
			}
			after, err := os.ReadFile(db)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatalf("the database file changed (%d → %d bytes)", len(before), len(after))
			}
			if got := backupNames(t, h); got != nil {
				t.Errorf("backups = %v", got)
			}
			// What does not need the database still works.
			h.mustRun("config", "show")
			h.mustRun("help")
		})
	}
}
