package cli

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoldenLinksDue: links and the due date are put on, changed, taken off,
// printed in every format, filtered by and sorted by.
func TestGoldenLinksDue(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	const pull, run = "https://github.com/example/web/pull/5", "https://github.com/example/web/actions/runs/1"
	tr.run([]step{
		a("init"),
		a("add", "Update the parser", "-p", "2", "--due", "2026-01-09", "--link", pull+" PR 5", "--link", run),
		a("add", "Look at the limit again", "--due", "2026-01-02", "-a", "alice", "-l", "web", "--thread", "web__limit"),
		a("add", "Late", "--due", "2025-12-31"),
		a("add", "No date", "-p", "1"),
		a("show", "1"),
		a("show", "1", "--format", "tsv"),
		a("show", "1", "--format", "json"),
		a("ls"),
		a("ls", "--format", "tsv"),
		a("ls", "--due-by", "today"),
		a("ls", "--due-by", "2026-01-09", "--sort", "due", "--format", "json"),
		a("ls", "--sort", "due"),
		a("ls", "--due-by", "2025-01-01"),
		a("ls", "--grep", "PULL/5"),
		a("board"),
		a("board", "--format", "tsv"),
		a("edit", "1", "--link", "https://example.com/notes?a=1,2 notes, v2", "--link", run+" CI"),
		a("edit", "1", "--unlink", pull, "--due", "2026-02-01"),
		a("show", "1"),
		a("edit", "1", "--link", run, "--unlink", "https://nope.example/"),
		a("edit", "1", "--due", "", "--unlink", run, "--unlink", "https://example.com/notes?a=1,2"),
		a("show", "1"),
		a("show", "1", "--format", "json"),
		a("add", "x", "--due", "2026-02-30"),
		a("add", "x", "--due", "tomorrow"),
		a("add", "x", "--link", "javascript:alert(1)"),
		a("edit", "2", "--due", "1/9"),
		a("edit", "2", "--link", "example.com"),
		a("edit", "2"),
		a("ls", "--due-by", "soon"),
		a("ls", "--due-by", ""),
		a("ls", "--sort", "title"),
		a("ls", "--all", "--sort", "due", "--format", "tsv"),
	})
	tr.check("links-due")
}

// A guarded role puts an item with a guard label in review and changes
// nothing else of it, links and the due date included.
func TestLinksDueFollowTheGuard(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig("[policy]\nguard_labels = [\"feature\"]\n[policy.roles.worker]\nguarded = true\n")
	h.mustRun("add", "a feature", "-l", "feature")
	worker := map[string]string{"ATASK_ROLE": "worker"}
	h.fails(4, worker, "edit", "1", "--due", "2026-02-01")
	h.fails(4, worker, "edit", "1", "--link", "https://example.com/")
	h.fails(4, worker, "edit", "1", "-s", "review", "--due", "2026-02-01")
	h.fails(4, worker, "edit", "1", "-s", "review", "--unlink", "https://example.com/")
	if _, errOut, code := h.run("", worker, "edit", "1", "-s", "review"); code != 0 {
		t.Fatalf("edit -s review: exit %d, %s", code, errOut)
	}
}

// TestMigrateV7 moves a database of the version before links and due dates.
func TestMigrateV7(t *testing.T) {
	h := newHarness(t)
	path := filepath.Join(h.workspace(), "atask.db")
	text, err := os.ReadFile(filepath.Join("..", "store", "testdata", "schema-v7.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(h.workspace(), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(text) + v5Data + "UPDATE items SET report = 'done' WHERE id = 7;\nPRAGMA user_version = 7;"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if errOut := h.fails(3, nil, "ls"); !strings.Contains(errOut, "schema version 7; this atask uses 8") || !strings.Contains(errOut, "atask migrate --apply") {
		t.Fatalf("ls: stderr %q", errOut)
	}
	before := readFile(t, path)
	dry := h.mustRun("migrate")
	if readFile(t, path) != before {
		t.Fatal("atask migrate (without --apply) changed the database file")
	}
	if !strings.Contains(dry, "items.due and items.links") || strings.Contains(dry, "items.report") {
		t.Fatalf("migrate = %s", dry)
	}
	h.mustRun("migrate", "--apply")
	if got := h.mustRun("report", "7"); got != "done\n" {
		t.Fatalf("report = %q", got)
	}
	h.mustRun("edit", "3", "--due", "2026-02-01", "--link", "https://example.com/ doc")
	if got := h.mustRun("show", "3"); !strings.Contains(got, "due:      2026-02-01\nlink:     https://example.com/ doc\n") {
		t.Fatalf("show 3 = %s", got)
	}
}

// An atask older than the database says so and leaves the file alone.
func TestNewerDatabase(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "x")
	path := filepath.Join(h.workspace(), "atask.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 9"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, path)
	for _, args := range [][]string{{"ls"}, {"add", "y"}, {"migrate"}, {"migrate", "--apply"}} {
		errOut := h.fails(1, nil, args...)
		if !strings.Contains(errOut, "the database schema version 9 is newer than this atask (8)") || !strings.Contains(errOut, "hint: use a newer atask") {
			t.Errorf("atask %s: stderr %q", strings.Join(args, " "), errOut)
		}
	}
	if readFile(t, path) != before {
		t.Fatal("the database file changed")
	}
}
