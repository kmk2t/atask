package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/store"
)

const backlogConfig = `
[status.backlog]
kind = "parked"
desc = "Not now; moved back with atask edit <n> -s open"

[status.blocked]
kind = "parked"
desc = "Waits for another item to finish"
`

func TestGoldenStatuses(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	tr.run([]step{a("init")})
	h.writeConfig(backlogConfig)
	tr.run([]step{
		a("add", "Someday", "-s", "backlog"),
		a("add", "Now"),
		a("add", "Next", "--thread", "demo"),
		a("edit", "3", "-s", "blocked"),
		a("add", "x", "-s", "foo"),
		a("edit", "2", "-s", "foo"),
		a("edit", "2", "-s", ""),
		a("ls"),
		a("ls", "-s", "backlog"),
		a("ls", "-s", "backlog,blocked", "--format", "tsv"),
		a("ls", "-s", "foo"),
		a("ls", "-s", "+x"),
		a("ls", "--all"),
		a("statuses"),
		a("statuses", "--format", "tsv"),
		a("statuses", "--format", "json"),
		a("statuses", "x"),
		a("config", "show"),
	})
	h.writeConfig(`
[status.backlog]
kind = "parked"
desc = "Not now; moved back with atask edit <n> -s open"
`)
	tr.run([]step{
		a("statuses"),
		a("ls", "-s", "blocked"),
		a("edit", "3", "-a", "alice", "-l", "later"),
		a("edit", "3", "-s", "blocked"),
		a("edit", "3", "-s", "open"),
		a("statuses"),
	})
	tr.check("statuses")
}

func TestParkedStatus(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(backlogConfig + `
[policy.roles.worker]
deny = ["done", "cancel", "reopen"]
`)
	h.mustRun("add", "Someday", "-s", "backlog", "--thread", "demo")
	h.mustRun("add", "Now", "--thread", "demo")
	h.mustRun("edit", "2", "-s", "backlog")
	for _, n := range []string{"1", "2"} {
		out := h.mustRun("show", n, "--format", "json")
		if !strings.Contains(out, `"status": "backlog"`) || !strings.Contains(out, `"closed_at": null`) {
			t.Fatalf("item %s:\n%s", n, out)
		}
	}
	if got := h.mustRun("ls"); got != "" {
		t.Fatalf("ls shows parked items:\n%s", got)
	}
	for _, args := range [][]string{{"ls", "-s", "backlog"}, {"ls", "--all"}, {"ls", "--thread", "demo", "--all"}} {
		if got := h.mustRun(args...); strings.Count(got, "[backlog]") != 2 {
			t.Errorf("atask %s:\n%s", strings.Join(args, " "), got)
		}
	}
	if got := h.mustRun("ls", "--closed"); got != "" {
		t.Errorf("ls --closed shows parked items:\n%s", got)
	}
	for args, want := range map[string]string{"awaiting demo": "", "counts": "demo\t0\n", "open-count demo": "0\n"} {
		if got := h.mustRun(strings.Fields(args)...); got != want {
			t.Errorf("atask %s = %q, want %q", args, got, want)
		}
	}
	worker := map[string]string{"ATASK_ROLE": "worker"}
	h.fails(4, worker, "edit", "1", "-s", "done")
	h.fails(4, worker, "edit", "1", "-s", "cancelled")
	if _, errOut, code := h.run("", worker, "edit", "1", "-s", "open"); code != 0 {
		t.Fatalf("worker: edit -s open: %s", errOut)
	}
	h.mustRun("done", "1")
	h.fails(4, worker, "edit", "1", "-s", "backlog")
	h.mustRun("edit", "1", "-s", "backlog")
	if out := h.mustRun("show", "1", "--format", "json"); !strings.Contains(out, `"closed_at": null`) {
		t.Fatalf("closed_at after done → backlog:\n%s", out)
	}
	h.writeConfig(backlogConfig + `
[post]
idea = { status = "backlog" }
`)
	if _, errOut, code := h.run("", map[string]string{"ATASK_THREAD": "demo"}, "post", "idea", "a thought"); code != 0 {
		t.Fatalf("post idea: %s", errOut)
	}
	if got := h.mustRun("ls", "-s", "backlog", "-l", "idea"); !strings.Contains(got, "a thought") {
		t.Fatalf("ls -s backlog -l idea = %q", got)
	}
}

func TestUnknownStatus(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "x")
	for _, args := range [][]string{{"add", "y", "-s", "foo"}, {"edit", "1", "-s", "foo"}, {"edit", "1", "-s", "backlog"}} {
		errOut := h.fails(1, nil, args...)
		if !strings.Contains(errOut, "statuses: open, waiting, review, done, cancelled (see: atask statuses)") {
			t.Errorf("atask %s: %q", strings.Join(args, " "), errOut)
		}
	}
	out, errOut, code := h.run("", nil, "ls", "-s", "foo")
	if code != 0 || out != "" || errOut != "atask: warning: status \"foo\" is not in config.toml (see: atask statuses)\n" {
		t.Fatalf("ls -s foo: exit %d, %q, %q", code, out, errOut)
	}
	h.mustRun("ls", "-s", "open,cancelled")
}

func v5DB(t *testing.T, path, data string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "store", "testdata", "schema-v5.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(text) + data + "\nPRAGMA user_version = 5;"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

const v5Data = `
INSERT INTO items (id, title, status, assignee, priority, labels, thread, created_at, updated_at, closed_at) VALUES
  (3, 'Someday', 'open', '', 0, 'backlog', '', '2026-01-01T00:00:00+09:00', '2026-01-01T00:00:00+09:00', NULL),
  (7, 'Shipped', 'done', 'alice', 2, 'release', 'web__login', '2026-01-01T00:00:00+09:00', '2026-01-02T00:00:00+09:00', '2026-01-02T00:00:00+09:00'),
  (1001, 'Which name?', 'waiting', 'さくら', 0, 'question', 'web__login', '2026-01-03T00:00:00+09:00', '2026-01-03T00:00:00+09:00', NULL),
  (1002, 'Old idea', 'cancelled', '', 0, '', '', '2026-01-03T00:00:00+09:00', '2026-01-04T00:00:00+09:00', '2026-01-04T00:00:00+09:00');
INSERT INTO comments (item_id, author, body, created_at) VALUES
  (7, 'human', 'shipped', '2026-01-02T00:00:00+09:00'),
  (1001, 'worker', 'two names', '2026-01-03T00:00:00+09:00'),
  (1002, 'human', 'not needed', '2026-01-04T00:00:00+09:00');
`

func TestMigrateV5(t *testing.T) {
	h := newHarness(t)
	db := filepath.Join(h.workspace(), "atask.db")
	v5DB(t, db, v5Data)
	before := readFile(t, db)

	for _, args := range [][]string{
		{"ls"}, {"show", "7"}, {"add", "x"}, {"edit", "3", "-s", "open"}, {"done", "3"}, {"comment", "3", "x"},
		{"awaiting", "web__login"}, {"counts"}, {"open-count", "web__login"}, {"keep", "web__login"},
		{"statuses"}, {"backup"}, {"init"},
	} {
		errOut := h.fails(3, nil, args...)
		if !strings.Contains(errOut, "schema version 5") || strings.Contains(errOut, "0.x") ||
			!strings.Contains(errOut, "hint: run `atask migrate`") {
			t.Errorf("atask %s: stderr %q", strings.Join(args, " "), errOut)
		}
	}
	h.mustRun("config", "show")

	tr := &transcript{h: h}
	tr.run([]step{
		a("migrate"),
		a("migrate", "--format", "tsv"),
		a("migrate", "--format", "json"),
	})
	if readFile(t, db) != before {
		t.Fatal("atask migrate (without --apply) changed the database file")
	}
	if got := backupNames(t, h); got != nil {
		t.Fatalf("backups after the dry run: %v", got)
	}
	tr.run([]step{
		a("migrate", "--apply"),
		a("migrate", "--apply"),
		a("ls", "--all", "--format", "tsv"),
		a("show", "7"),
		a("show", "1001"),
		a("show", "1002"),
		a("statuses"),
		a("add", "new"),
	})
	tr.check("migrate-v5")

	for _, n := range backupNames(t, h) {
		if strings.HasPrefix(n, "atask-pre-") {
			t.Fatalf("a copy was made before the move: %s", n)
		}
	}
	if v, tables, err := store.FileVersion(context.Background(), db); err != nil || v != store.SchemaVersion || tables != 3 {
		t.Fatalf("after: version %d, %d tables, %v", v, tables, err)
	}
	if n := tableRows(t, db, "label_names"); n != 0 {
		t.Fatalf("label_names has %d rows", n)
	}
	if n := tableRows(t, db, "comments"); n != 3 {
		t.Fatalf("%d comments", n)
	}
}

func tableRows(t *testing.T, path, table string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
