package cli

import (
	"strings"
	"testing"
)

const assigneesConfig = `
[post]
start    = { status = "done" }
question = { status = "waiting", assignee = "manager" }

[policy]
guard_labels = ["feature"]

[policy.roles.worker]
guarded = true

[policy.roles.reader]
deny = ["edit"]

[assignees]
how_to_add = "ask the manager to add it to [assignees] in config.toml"

[assignees.names]
user    = { kind = "person", desc = "The human: does it (open) or answers it (waiting, review)" }
manager = { kind = "agent",  desc = "The coordinator" }

[[assignees.shapes]]
shape = "worker:{repo}/{task}"
kind  = "agent"
desc  = "A worker session that has the item in hand"
`

func TestGoldenAssignees(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	tr.run([]step{
		a("init"),
		// without [assignees] any name goes, as before
		a("add", "Anything goes", "-a", "session:atask/x"),
		a("add", "Old name", "-a", "session:web/login"),
		a("add", "Finished", "-a", "session:atask/x"),
		a("done", "3"),
		a("add", "Nobody has it"),
		a("assignees"),
		a("ls", "--who", "people"),
		a("ls", "--who", "agents"),
	})
	h.writeConfig(assigneesConfig)
	tr.run([]step{
		a("assignees"),
		a("assignees", "--format", "tsv"),
		a("assignees", "--format", "json"),
		a("add", "Typo", "-a", "manger"),
		a("add", "Not a shape", "-a", "worker:a/b/c"),
		a("add", "Fine", "-a", "worker:atask/assignees"),
		a("add", "For the human", "-a", "user", "-s", "waiting"),
		a("add", "Cleared", "-a", ""),
		a("edit", "1", "-a", "usr"),
		a("edit", "1", "-a", ""),
		// a change without -a does not look at the name the item has
		a("edit", "2", "-p", "1"),
		a("ls", "--who", "people"),
		a("ls", "--who", "agents"),
		a("ls", "--who", "nobody"),
		a("ls", "--who", "nobody", "--all", "--format", "tsv"),
		a("ls", "--who", "robots"),
		a("ls", "--who", "people", "-a", "user"),
		// rename
		a("assignees", "rename", "session:web/login", "worker:web/login"),
		a("assignees", "rename", "session:*", "worker:*"),
		a("assignees", "rename", "session:*", "workr:*"),
		a("assignees", "rename", "session:*", "nobody-here"),
		a("assignees", "rename", "session:*", "session:*"),
		a("assignees", "rename", "session:atask/x", ""),
		a("assignees", "rename", "gone", "manager"),
		a("assignees", "rename", "gone:*", "worker:*"),
		e(workerR, "assignees", "rename", "session:*", "worker:*", "--apply"),
		e(readerR, "assignees", "rename", "session:*", "worker:*", "--apply"),
		a("assignees", "rename", "session:*", "worker:*", "--format", "tsv"),
		a("assignees", "rename", "session:*", "worker:*", "--format", "json"),
		a("assignees", "rename", "session:*", "worker:*", "--apply"),
		a("assignees", "rename", "session:*", "worker:*", "--apply"),
		a("ls", "--all"),
		a("assignees"),
		a("assignees", "rename", "worker:atask/x", "manager", "--apply", "--format", "json"),
		a("assignees", "--apply"),
		a("assignees", "rename", "x"),
		a("assignees", "nope"),
		a("config", "show"),
	})
	tr.check("assignees")
}

func TestAssigneesRenameKeepsUpdatedAt(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "one", "-a", "session:a/b")
	h.mustRun("add", "two", "-a", "session:a/c")
	h.mustRun("add", "three", "-a", "lead")
	h.mustRun("done", "2")
	before := itemsJSON(t, h)
	times := updatedAt(t, h)
	h.mustRun("assignees", "rename", "session:*", "worker:*")
	if got := itemsJSON(t, h); !jsonEqual(got, before) {
		t.Fatal("a dry run changed the items")
	}
	h.mustRun("assignees", "rename", "session:*", "worker:*", "--apply")
	got := map[float64]string{}
	for _, it := range itemsJSON(t, h) {
		got[it["id"].(float64)] = it["assignee"].(string)
	}
	if got[1] != "worker:a/b" || got[2] != "worker:a/c" || got[3] != "lead" {
		t.Fatalf("after rename: %v", got)
	}
	if after := updatedAt(t, h); !jsonEqual(after, times) {
		t.Fatalf("updated_at changed: %v → %v", times, after)
	}
	if out := h.mustRun("show", "1"); strings.Contains(out, "comments") {
		t.Fatalf("rename wrote a comment:\n%s", out)
	}
}
