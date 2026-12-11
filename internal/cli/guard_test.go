package cli

import (
	"strings"
	"testing"
)

// TestGuardLabels: items with a guard label can be changed only by roles that
// are not guarded. A guarded role may comment on them and put them in review,
// and may not add or remove the label. Items without it are free.
func TestGuardLabels(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[policy]
guard_labels = ["feature"]

[policy.roles.worker]
guarded = true

[policy.roles.designer]
guarded = true
deny = ["edit"]

[policy.roles.free]
deny = ["keep-open"]
`)
	worker := map[string]string{"ATASK_ROLE": "worker"}
	lead := map[string]string{"ATASK_ROLE": "lead"} // not listed: not guarded
	free := map[string]string{"ATASK_ROLE": "free"} // listed, but not guarded
	ok := func(env map[string]string, args ...string) {
		t.Helper()
		if out, errOut, code := h.run("", env, args...); code != 0 {
			t.Fatalf("atask %s: exit %d\n%s%s", strings.Join(args, " "), code, out, errOut)
		}
	}
	refused := func(env map[string]string, args ...string) string {
		t.Helper()
		msg := h.fails(4, env, args...)
		if !strings.Contains(msg, "policy.guard_labels") && !strings.Contains(msg, "policy.roles") {
			t.Errorf("atask %s: no reason: %q", strings.Join(args, " "), msg)
		}
		return msg
	}
	show := func(n string) string { return h.mustRun("show", n, "--format", "json") }

	ok(lead, "add", "Feature A", "-l", "feature") // 1
	ok(lead, "add", "Plain")                      // 2
	ok(lead, "add", "Feature B", "-l", "feature") // 3

	// A guarded role may comment and put the item in review.
	ok(worker, "comment", "1", "done as far as I can tell")
	ok(worker, "edit", "1", "-s", "review")
	ok(worker, "edit", "1", "-s", "review") // again: nothing to change
	review := show("1")
	if !strings.Contains(review, `"status": "review"`) {
		t.Fatalf("item 1 is not in review:\n%s", review)
	}

	// Nothing else, however it is spelled.
	msg := refused(worker, "edit", "1", "-s", "open")
	if !strings.Contains(msg, `item atask-1:`) || !strings.Contains(msg, `"feature"`) {
		t.Errorf("reason does not say which item and label: %q", msg)
	}
	refused(worker, "edit", "1", "-s", "waiting")
	refused(worker, "edit", "1", "-s", "done")
	refused(worker, "edit", "1", "-s", "cancelled")
	refused(worker, "edit", "1", "-s", "review", "-p", "1")
	refused(worker, "edit", "1", "-s", "review", "-a", "worker")
	refused(worker, "edit", "1", "--title", "other")
	refused(worker, "edit", "1", "-p", "1")
	refused(worker, "edit", "1", "-l", "blocker")
	refused(worker, "done", "1")
	refused(worker, "done", "1", "-m", "finished")
	refused(worker, "cancel", "1", "-m", "no")
	refused(worker, "reopen", "1")

	// The label cannot be taken off to get around it, nor put on.
	refused(worker, "edit", "1", "--unlabel", "feature")
	refused(worker, "edit", "1", "-s", "review", "--unlabel", "feature")
	refused(worker, "edit", "2", "-l", "feature")
	refused(worker, "edit", "2", "-l", "a,feature")
	refused(worker, "add", "Sneaky", "-l", "feature")
	if got := show("1"); got != review {
		t.Errorf("item 1 changed by refused commands:\n--- before ---\n%s\n--- after ---\n%s", review, got)
	}
	if out := h.mustRun("ls", "--all", "-l", "feature"); strings.Contains(out, "Sneaky") || strings.Contains(out, "Plain") {
		t.Errorf("label feature went to the wrong items:\n%s", out)
	}

	// A closed item cannot be reopened through review either.
	ok(lead, "done", "3", "-m", "shipped")
	refused(worker, "edit", "3", "-s", "review")
	refused(worker, "reopen", "3")

	// Items without the label: every operation works for the same role.
	ok(worker, "edit", "2", "-p", "1", "-l", "blocker", "-a", "lead")
	ok(worker, "edit", "2", "-s", "waiting")
	ok(worker, "done", "2", "-m", "fine")
	ok(worker, "reopen", "2")
	ok(worker, "cancel", "2", "-m", "not needed")
	ok(worker, "add", "Stuck on a thing", "-l", "blocker") // 4
	ok(worker, "post", "question", "Which one?", "--thread", "t")
	ok(worker, "edit", "4", "--unlabel", "blocker")
	ok(worker, "done", "4")

	// Roles that are not guarded can do all of it, with a guard label too.
	for _, env := range []map[string]string{lead, free} {
		ok(env, "edit", "1", "-p", "2", "-s", "open")
		ok(env, "edit", "1", "-l", "feature") // already there
		ok(env, "edit", "1", "-s", "review")
	}
	ok(lead, "edit", "1", "--unlabel", "feature")
	ok(lead, "edit", "1", "-l", "feature")
	ok(lead, "done", "1", "-m", "ok")
	ok(lead, "reopen", "1")
	ok(lead, "cancel", "1", "-m", "no longer wanted")
	ok(free, "add", "Another feature", "-l", "feature")

	// The role's own deny list still applies.
	refused(map[string]string{"ATASK_ROLE": "designer"}, "edit", "5", "-s", "review")
}

// The reason and the hint: the role's "ask" text when there is one.
func TestGuardHint(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[policy]
guard_labels = ["feature"]

[policy.roles.worker]
guarded = true
ask = "ask the manager"
`)
	h.mustRun("add", "A feature", "-l", "feature")
	msg := h.fails(4, map[string]string{"ATASK_ROLE": "worker"}, "done", "1")
	for _, want := range []string{`role "worker" may not done item atask-1`, `"feature"`, "ask the manager"} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
	// Without "ask" the hint says what a guarded role can do.
	h.writeConfig("[policy]\nguard_labels = [\"feature\"]\n[policy.roles.worker]\nguarded = true\n")
	msg = h.fails(4, map[string]string{"ATASK_ROLE": "worker"}, "done", "1")
	if !strings.Contains(msg, "set it to review") {
		t.Errorf("no hint:\n%s", msg)
	}
	// guarded without guard_labels guards nothing.
	h.writeConfig("[policy.roles.worker]\nguarded = true\n")
	if _, errOut, code := h.run("", map[string]string{"ATASK_ROLE": "worker"}, "done", "1"); code != 0 {
		t.Errorf("guarded without guard_labels refused: %s", errOut)
	}
}
