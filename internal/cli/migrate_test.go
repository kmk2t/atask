package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/store"
)

// oldDB writes a 0.x database of the given schema version: the 0.x schema
// (../store/testdata/schema-0x.sql, the SQL of fea10c2) up to that version,
// then data.
func oldDB(t *testing.T, path string, version int, data string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "store", "testdata", "schema-0x.sql"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile(`(?m)^-- version \d+\n`).Split(string(text), -1)[1:]
	if len(blocks) != 4 {
		t.Fatalf("schema-0x.sql has %d versions", len(blocks))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.Join(blocks[:version], "\n") + data + fmt.Sprintf("\nPRAGMA user_version = %d;", version)
	if _, err := db.Exec(script); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// migrateHarness has a version 4 database with testdata/migrate-data.sql.
func migrateHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	data, err := os.ReadFile(filepath.Join("testdata", "migrate-data.sql"))
	if err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(h.workspace(), "atask.db")
	oldDB(t, db, 4, string(data))
	return h, db
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestGoldenMigrate moves testdata/migrate-data.sql and shows every item it
// became: numbers, statuses, assignees, labels, descriptions and comments.
func TestGoldenMigrate(t *testing.T) {
	h, _ := migrateHarness(t)
	tr := &transcript{h: h}
	steps := []step{
		a("migrate"),
		a("migrate", "--format", "tsv"),
		a("migrate", "--format", "json"),
		a("ls"),
		a("migrate", "--apply"),
		a("migrate", "--apply"),
		a("migrate"),
		a("migrate", "--format", "json"),
		a("migrate", "x"),
		a("ls"),
		a("ls", "--all", "--format", "tsv"),
	}
	for _, id := range []string{"1", "2", "3", "4", "5", "12", "1001", "1002", "1003", "1004", "1005", "1006", "1007", "1008",
		"1009", "1010", "1011", "1012", "1013", "1014"} {
		steps = append(steps, a("show", id))
	}
	steps = append(steps,
		a("show", "1015"),
		a("show", "2", "--format", "json"),
		a("ls", "-l", "atask-core", "--all"),
		a("ls", "--thread", "web__login", "--all"),
		a("ls", "-s", "waiting", "-a", "さくら"),
		// the migrated database is an ordinary one
		a("done", "1005", "-m", "確認済み"),
		a("keep-open", "--off", "--thread", "api__search"),
		a("add", "a new item"),
	)
	tr.run(steps)
	tr.check("migrate")
}

// TestMigrateAcceptance is the ticket's list: the dry run changes not one
// byte, --apply copies the database first and is a no-op the second time,
// and the four queries for session managers answer what 0.x answered.
func TestMigrateAcceptance(t *testing.T) {
	h, db := migrateHarness(t)
	before := readFile(t, db)
	for _, format := range []string{"text", "tsv", "json"} {
		h.mustRun("migrate", "--format", format)
	}
	if readFile(t, db) != before {
		t.Fatal("atask migrate (without --apply) changed the database file")
	}
	if got := backupNames(t, h); got != nil {
		t.Fatalf("backups after the dry run: %v", got)
	}

	out := h.mustRun("migrate", "--apply", "--format", "json")
	for _, want := range []string{`"todos": 6`, `"entries": 8`, `"tickets": 5`, `"keep_open": 1`, `"entry_offset": 1000`,
		`"items": 20`, `"comments": 5`, `"changed_threads": []`, `"migrated": true`} {
		if !strings.Contains(out, want) {
			t.Errorf("migrate --apply: no %s in\n%s", want, out)
		}
	}
	// No copy before the move (the daily copy and atask backup are there for that).
	for _, n := range backupNames(t, h) {
		if strings.HasPrefix(n, "atask-pre-") {
			t.Fatalf("a copy was made before the move: %s", n)
		}
	}
	if v, tables, err := store.FileVersion(context.Background(), db); err != nil || v != store.SchemaVersion || tables != 3 {
		t.Fatalf("after: version %d, %d tables, %v", v, tables, err)
	}
	if n := itemCount(t, db); n != 20 {
		t.Fatalf("%d items, want 20", n)
	}

	// A second --apply does nothing.
	list := h.mustRun("ls", "--all", "--format", "json")
	if got := h.mustRun("migrate", "--apply"); !strings.HasPrefix(got, "nothing to migrate") {
		t.Fatalf("second --apply printed %q", got)
	}
	if got := h.mustRun("ls", "--all", "--format", "json"); got != list {
		t.Fatal("the second --apply changed the items")
	}
	if got := backupNames(t, h); len(got) != 0 {
		t.Fatalf("backups after the second --apply: %v", got)
	}

	// What 0.x (fea10c2) answered for this data, with the default config:
	// only entries counted, so the todos and tickets of web__login and
	// docs__guide change nothing. Numbers of entries are 1000 higher now.
	queries := []struct {
		args []string
		old  string
	}{
		{[]string{"counts"}, "api__search\t1\ndocs__guide\t0\nweb__login\t3\n"},
		{[]string{"awaiting", "web__login", "--format", "tsv"}, "done\t1005\n"},
		{[]string{"awaiting", "web__login"}, "done\n"},
		{[]string{"awaiting", "api__search"}, ""},
		{[]string{"awaiting", "docs__guide"}, ""},
		{[]string{"awaiting", "nope"}, ""},
		{[]string{"open-count", "web__login"}, "1\n"},
		{[]string{"open-count", "api__search"}, "2\n"},
		{[]string{"open-count", "docs__guide"}, "0\n"},
		{[]string{"open-count", "nope"}, "-\n"},
		{[]string{"keep", "api__search"}, "dev server を動かしている\n"},
		{[]string{"keep", "web__login"}, ""},
		{[]string{"keep", "docs__guide"}, ""},
	}
	for _, q := range queries {
		if got := h.mustRun(q.args...); got != q.old {
			t.Errorf("atask %s = %q, 0.x answered %q", strings.Join(q.args, " "), got, q.old)
		}
	}
}

// TestMigrateEveryOldVersion: databases of versions 1 to 3 lack the tables
// (and the column) that came later.
func TestMigrateEveryOldVersion(t *testing.T) {
	entries := `
INSERT INTO threads (name, keep_open, created_at) VALUES ('demo', 'tunnel', '2026-01-01T00:00:00+09:00');
INSERT INTO entries (thread, kind, title, status, author, created_at) VALUES ('demo', 'request', 'PR', 'open', 'worker', '2026-01-01T00:00:00+09:00');
`
	todos := `
INSERT INTO todos (id, title, added_on, updated_at) VALUES (7, 'a todo', '2026-01-01', '2026-01-01T00:00:00+09:00');
`
	tickets := `
INSERT INTO series (name, dir) VALUES ('s', 'tickets');
INSERT INTO tickets (series, key, title, path, body_hash, updated_at) VALUES ('s', 'T1', 'a ticket', 'T1.md', 'h', '2026-01-01T00:00:00+09:00');
`
	cases := []struct {
		version int
		data    string
		want    string
	}{
		{1, entries, "1\twaiting\t0\tPR\t\trequest\tdemo\n2\topen\t0\ttunnel\t\tkeep\tdemo\n"},
		{2, entries + todos, "7\topen\t0\ta todo\t\t\t\n1001\twaiting\t0\tPR\t\trequest\tdemo\n1002\topen\t0\ttunnel\t\tkeep\tdemo\n"},
		{3, entries + todos + tickets, "7\topen\t0\ta todo\t\t\t\n1001\twaiting\t0\tPR\t\trequest\tdemo\n" +
			"1002\topen\t0\ta ticket\t\tdraft,s\t\n1003\topen\t0\ttunnel\t\tkeep\tdemo\n"},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("v%d", tc.version), func(t *testing.T) {
			h := newHarness(t)
			db := filepath.Join(h.workspace(), "atask.db")
			oldDB(t, db, tc.version, tc.data)
			h.fails(3, nil, "ls")
			if out := h.mustRun("migrate"); !strings.Contains(out, fmt.Sprintf("schema version %d", tc.version)) {
				t.Errorf("migrate printed %q", out)
			}
			h.mustRun("migrate", "--apply")
			if v, tables, err := store.FileVersion(context.Background(), db); err != nil || v != store.SchemaVersion || tables != 3 {
				t.Fatalf("after: version %d, %d tables, %v", v, tables, err)
			}
			tableRows(t, db, "label_names")
			// id status priority title assignee labels thread
			all := tsvColumns(h.mustRun("ls", "--all", "--format", "tsv"), 7)
			if all != tc.want {
				t.Errorf("items =\n%s\nwant\n%s", all, tc.want)
			}
			if got := h.mustRun("awaiting", "demo", "--format", "tsv"); !strings.HasPrefix(got, "request\t") {
				t.Errorf("awaiting = %q", got)
			}
			if got := h.mustRun("keep", "demo"); got != "tunnel\n" {
				t.Errorf("keep = %q", got)
			}
		})
	}
}

// tsvColumns keeps the first n columns of every line, ordered by number.
func tsvColumns(out string, n int) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	byID := map[int]string{}
	var ids []int
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) < n {
			continue
		}
		var id int
		fmt.Sscanf(f[0], "%d", &id)
		byID[id] = strings.Join(f[:n], "\t") + "\n"
		ids = append(ids, id)
	}
	// insertion sort: a handful of lines
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j] < ids[j-1]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(byID[id])
	}
	return b.String()
}

// TestMigrateNothingToDo: without a database, and with a current one,
// migrate says so, succeeds and writes nothing.
func TestMigrateNothingToDo(t *testing.T) {
	h := newHarness(t)
	if err := os.MkdirAll(h.workspace(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"migrate"}, {"migrate", "--apply"}} {
		if got := h.mustRun(args...); !strings.HasPrefix(got, "nothing to migrate: there is no database") {
			t.Errorf("atask %s = %q", strings.Join(args, " "), got)
		}
	}
	entries, err := os.ReadDir(h.workspace())
	if err != nil || len(entries) != 0 {
		t.Fatalf("migrate created %v (%v)", entries, err)
	}

	h.mustRun("init")
	h.mustRun("add", "an item")
	db := filepath.Join(h.workspace(), "atask.db")
	names := backupNames(t, h)
	for _, args := range [][]string{{"migrate"}, {"migrate", "--apply"}} {
		if got := h.mustRun(args...); got != "nothing to migrate: the database is already in the current format\n" {
			t.Errorf("atask %s = %q", strings.Join(args, " "), got)
		}
	}
	if n := itemCount(t, db); n != 1 {
		t.Fatalf("%d items", n)
	}
	if got := backupNames(t, h); len(got) != len(names) {
		t.Fatalf("backups = %v, were %v", got, names)
	}
}

// TestMigrateUsesTheConfig: the status and assignee of open entries come
// from the presets (also when the config still has the 0.x [inbox] kinds),
// and the comments are written as identity.default_role.
func TestMigrateUsesTheConfig(t *testing.T) {
	h, _ := migrateHarness(t)
	h.writeConfig(`
[identity]
default_role = "manager"

[post]
start    = { status = "done" }
decision = { status = "done" }
request  = { status = "waiting", assignee = "管理" }
done     = { status = "review",  assignee = "管理" }
wait     = { status = "done" }
`)
	// Only the open "wait" entry is left without an assignee (3 with the default config).
	if got := h.mustRun("migrate"); !strings.Contains(got, "\nopen entries that would get no assignee: 1 ") {
		t.Errorf("migrate = %s", got)
	}
	h.mustRun("migrate", "--apply")
	got := tsvColumns(h.mustRun("ls", "--thread", "api__search", "--format", "tsv"), 7)
	want := "1006\twaiting\t0\tPR 作成\t管理\trequest\tapi__search\n" +
		// an open entry stays waiting even though its preset is created done
		"1007\twaiting\t0\tCI を待つ\t\twait\tapi__search\n" +
		"1014\topen\t0\tdev server を動かしている\t\tkeep\tapi__search\n"
	if got != want {
		t.Errorf("api__search =\n%s\nwant\n%s", got, want)
	}
	if got := h.mustRun("ls", "-s", "review", "-a", "管理"); !strings.HasPrefix(got, "atask-1005 ") {
		t.Errorf("review items of 管理 = %q", got)
	}
	if got := h.mustRun("show", "1002", "--format", "json"); !strings.Contains(got, `"author": "manager"`) {
		t.Errorf("show 1002 = %s", got)
	}
}
