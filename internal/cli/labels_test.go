package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

const labelsConfig = `
[post]
start    = { status = "done" }
question = { status = "waiting" }

[policy]
guard_labels = ["feature"]

[policy.roles.worker]
deny = ["add"]
guarded = true
ask = "ask the manager"

[policy.roles.reader]
deny = ["edit"]

[labels]
how_to_add = "ask the manager to add it to [labels] in config.toml"

[labels.names]
kaizen  = { desc = "a note on how the work is done", by = "manager" }
seen    = { desc = "a decision the manager has read", by = "manager" }
"判断"  = { desc = "needs a decision", by = "manager" }
feature = { desc = "a request from the user", by = "manager" }

[[labels.groups]]
name     = "repo"
desc     = "the repository the item is about"
by       = "manager, designer"
register = ["manager", "designer"]

[[labels.groups]]
name     = "series"
desc     = "a series of tickets (one design)"
by       = "designer"
register = ["designer"]

[labels.deny]
backlog = "backlog is a status: atask edit <n> -s backlog"
ready   = "ready is gone: leave it open"
`

var (
	manager  = map[string]string{"ATASK_ROLE": "manager"}
	designer = map[string]string{"ATASK_ROLE": "designer"}
	workerR  = map[string]string{"ATASK_ROLE": "worker"}
	readerR  = map[string]string{"ATASK_ROLE": "reader"}
)

func e(env map[string]string, args ...string) step { return step{args: args, env: env} }

func TestGoldenLabels(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	tr.run([]step{a("init")})
	tr.run([]step{
		a("add", "Old one", "-l", "backlog,heritage"),
		a("add", "Old two", "-l", "heritage,game"),
		a("add", "Open one", "-l", "ready,configs"),
		a("done", "1"),
		a("done", "2"),
	})
	h.writeConfig(labelsConfig)
	tr.run([]step{
		a("labels"),
		e(manager, "add", "Note", "-l", "kaizen,feature"),
		e(manager, "post", "question", "Which?", "--thread", "t1"),
		e(manager, "keep-open", "dev server", "--thread", "t1"),
		e(manager, "add", "Typo", "-l", "kaizn"),
		e(manager, "add", "Later", "-l", "backlog"),
		e(manager, "add", "New repo", "-l", "atask"),
		e(designer, "add", "New series", "-l", "label-status"),
		e(workerR, "edit", "3", "-l", "atask"),
		a("add", "Human", "-l", "x"),
		e(manager, "labels", "add", "repo", "atask"),
		e(manager, "labels", "add", "repo", "atask", "-d", "the atask repository"),
		e(manager, "labels", "add", "repo", "atask", "-d", "atask (kmk2t/atask)"),
		e(manager, "labels", "add", "series", "label-status", "-d", "labels and statuses"),
		e(designer, "labels", "add", "series", "label-status", "-d", "labels and statuses (docs/label-status.md)"),
		e(designer, "labels", "add", "repo", "label-status", "-d", "again"),
		e(designer, "labels", "add", "repo", "kaizen", "-d", "listed"),
		e(designer, "labels", "add", "repo", "backlog", "-d", "denied"),
		e(designer, "labels", "add", "repo", "start", "-d", "post"),
		e(designer, "labels", "add", "nope", "x", "-d", "no group"),
		e(manager, "add", "New repo", "-l", "atask"),
		e(manager, "edit", "3", "-l", "atask", "--unlabel", "configs"),
		e(manager, "edit", "3", "-p", "1"),
		a("ls", "-l", "ready", "--all"),
		e(manager, "labels", "rm", "atask"),
		e(manager, "labels", "rm", "nothing"),
		e(manager, "labels", "rm", "label-status"),
		a("labels"),
		a("labels", "--format", "tsv"),
		a("labels", "merge", "game", "atask"),
		a("labels", "merge", "game", "heritage"),
		a("labels", "merge", "game", "game"),
		e(readerR, "labels", "merge", "game", "atask", "--apply"),
		e(workerR, "labels", "merge", "game", "atask", "--apply"),
		e(manager, "labels", "merge", "game", "atask", "--apply"),
		e(manager, "labels", "merge", "game", "atask", "--apply"),
		a("labels", "--prune"),
		a("labels", "--prune", "--format", "json"),
		e(workerR, "labels", "--prune", "--apply"),
		e(readerR, "labels", "--prune", "--apply"),
		e(manager, "labels", "--prune", "--apply"),
		a("labels", "--prune"),
		a("labels", "--apply"),
		a("labels", "rm"),
		a("labels", "add", "repo", "x", "y"),
		a("labels", "x"),
		a("labels", "-d", "x"),
		a("ls", "--all"),
	})
	tr.check("labels")
}

func TestLabelsWithoutConfigAllowAnything(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "a", "-l", "anything,backlog")
	h.mustRun("edit", "1", "-l", "more")
	out := h.mustRun("labels")
	for _, want := range []string{"anything", "backlog", "more", "any", "keep", "no [labels]"} {
		if !strings.Contains(out, want) {
			t.Errorf("labels lacks %q:\n%s", want, out)
		}
	}
	if out := h.mustRun("labels", "--prune"); !strings.Contains(out, "nothing to take off") {
		t.Errorf("prune without [labels]: %q", out)
	}
	h.fails(1, nil, "labels", "add", "repo", "x", "-d", "y")
}

func itemsJSON(t *testing.T, h *harness) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal([]byte(h.mustRun("ls", "--all", "--format", "json")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func updatedAt(t *testing.T, h *harness) map[float64]any {
	m := map[float64]any{}
	for _, it := range itemsJSON(t, h) {
		m[it["id"].(float64)] = it["updated_at"]
	}
	return m
}

func TestLabelsTidyKeepsUpdatedAt(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "one", "-l", "old,both")
	h.mustRun("add", "two", "-l", "old,new")
	h.mustRun("add", "three", "-l", "new,kaizen")
	h.writeConfig(`
[labels.names]
new    = { desc = "the new name" }
kaizen = { desc = "improvement" }
`)
	before := itemsJSON(t, h)
	times := updatedAt(t, h)
	for _, args := range [][]string{{"labels", "merge", "old", "new"}, {"labels", "--prune"}} {
		h.mustRun(args...)
		if got := itemsJSON(t, h); !jsonEqual(got, before) {
			t.Fatalf("%v changed the items", args)
		}
	}
	backups := func() []string {
		m, _ := filepath.Glob(filepath.Join(h.workspace(), "backups", "atask-pre-labels-*.db"))
		return m
	}
	if len(backups()) != 0 {
		t.Fatal("a dry run made a backup")
	}
	h.mustRun("labels", "merge", "old", "new", "--apply")
	if n := len(backups()); n != 0 {
		t.Fatalf("merge --apply made %d copies of the database (it makes none)", n)
	}
	labels := map[float64]string{}
	for _, it := range itemsJSON(t, h) {
		var l []string
		for _, v := range it["labels"].([]any) {
			l = append(l, v.(string))
		}
		labels[it["id"].(float64)] = strings.Join(l, ",")
	}
	if labels[1] != "both,new" || labels[2] != "new" || labels[3] != "kaizen,new" {
		t.Fatalf("after merge: %v", labels)
	}
	h.mustRun("labels", "--prune", "--apply")
	if n := len(backups()); n != 0 {
		t.Fatalf("prune --apply made %d copies of the database (it makes none)", n)
	}
	if got := itemsJSON(t, h); got[0]["labels"] == nil {
		t.Fatal("no labels")
	}
	out := h.mustRun("ls", "-l", "both", "--all")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("both is still on an item:\n%s", out)
	}
	if got := updatedAt(t, h); !jsonEqual(got, times) {
		t.Fatalf("updated_at changed: %v → %v", times, got)
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestOldLabelsDoNotBlockOtherChanges(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "old", "-l", "gone,also-gone")
	h.writeConfig("[labels]\n")
	h.mustRun("edit", "1", "--title", "renamed", "-p", "2", "-s", "waiting")
	h.mustRun("edit", "1", "-l", "gone")
	if out := h.mustRun("ls", "-l", "gone", "--all"); !strings.Contains(out, "renamed") {
		t.Fatalf("ls -l gone:\n%s", out)
	}
	h.mustRun("edit", "1", "--unlabel", "gone")
	if out := h.mustRun("ls", "-l", "also-gone", "--all"); !strings.Contains(out, "renamed") || strings.Contains(out, "+gone") {
		t.Fatalf("after --unlabel:\n%s", out)
	}
	h.mustRun("done", "1")
}

func TestLabelsRmAfterTheGroupIsGone(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(labelsConfig)
	if _, errOut, code := h.run("", manager, "labels", "add", "repo", "atask", "-d", "atask itself"); code != 0 {
		t.Fatal(errOut)
	}
	h.writeConfig(strings.Replace(labelsConfig, `name     = "repo"`, `name     = "repository"`, 1))
	if out := h.mustRun("labels"); !strings.Contains(out, "registered in the group \"repo\", which [labels.groups] no longer has") {
		t.Fatalf("labels:\n%s", out)
	}
	h.fails(4, workerR, "labels", "rm", "atask")
	h.fails(4, readerR, "labels", "rm", "atask")
	if _, errOut, code := h.run("", manager, "labels", "rm", "atask"); code != 0 {
		t.Fatal(errOut)
	}
}

func TestEditAddAndRemoveTheSameLabel(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "x", "-l", "kaizen")
	h.writeConfig(labelsConfig)
	h.mustRun("edit", "1", "-l", "foo", "--unlabel", "foo")
	h.fails(1, nil, "edit", "1", "-l", "foo", "--unlabel", "bar")
}

func TestLabelsConfigErrors(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	for _, tc := range []struct{ cfg, want string }{
		{"[labels.names]\nx = { desc = \"a\" }\n[labels.deny]\nx = \"no\"\n", "both labels.names and labels.deny"},
		{"[labels.names]\nx = { by = \"me\" }\n", "desc"},
		{"[labels.names]\nx = { desc = \" \" }\n", "desc"},
		{"[labels.names]\n\"a b\" = { desc = \"x\" }\n", "spaces"},
		{"[[labels.groups]]\nname = \"repo\"\ndesc = \"a\"\nregister = [\"m\"]\n[[labels.groups]]\nname = \"repo\"\ndesc = \"b\"\nregister = [\"m\"]\n", "twice"},
		{"[[labels.groups]]\nname = \"repo\"\ndesc = \"a\"\n", "register is required"},
		{"[[labels.groups]]\nname = \"repo\"\ndesc = \"a\"\nregister = []\n", "register is required"},
		{"[[labels.groups]]\nname = \"repo\"\ndesc = \"a\"\nregister = [\"\"]\n", "empty role"},
		{"[[labels.groups]]\nname = \"repo\"\nregister = [\"m\"]\n", "desc"},
		{"[[labels.groups]]\ndesc = \"a\"\nregister = [\"m\"]\n", "name is required"},
		{"[labels.deny]\nstart = \"no\"\n", "[post] name"},
		{"[policy]\nguard_labels = [\"feature\"]\n[labels.deny]\nfeature = \"no\"\n", "guard_labels"},
		{"[labels.deny]\nkeep = \"no\"\n", "keep-open"},
	} {
		h.writeConfig(tc.cfg)
		errOut := h.fails(1, nil, "ls")
		if !strings.Contains(errOut, "config:") || !strings.Contains(errOut, tc.want) {
			t.Errorf("%q: stderr %q, want %q", tc.cfg, errOut, tc.want)
		}
	}
}
