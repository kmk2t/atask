package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestShadowedWorkspace: a script that runs `atask init .` in a fresh
// directory while ATASK_DB still points to another database (a session's
// real one) may read it with a warning, and may not write to it.
func TestShadowedWorkspace(t *testing.T) {
	h := newHarness(t)
	real := filepath.Join(h.root, "real")
	realWS := filepath.Join(real, ".atask")
	h.mustRun("init", real)
	h.mustRun("--db", realWS, "add", "real item")
	h.mustRun("init")
	env := map[string]string{"ATASK_DB": realWS, "ATASK_THREAD": "t"}

	for _, args := range [][]string{
		{"add", "demo"},
		{"post", "request", "merge"},
		{"edit", "1", "--title", "x"},
		{"done", "1"},
		{"comment", "1", "hi"},
		{"report", "1", "text"},
		{"keep-open", "reason"},
		{"migrate", "--apply"},
		{"web", "--no-open", "--port", "0"},
	} {
		msg := h.fails(4, env, args...)
		if !strings.Contains(msg, "refused to write: ATASK_DB points to") || !strings.Contains(msg, "unset ATASK_DB") {
			t.Fatalf("atask %s: %s", strings.Join(args, " "), msg)
		}
		if strings.Contains(msg, "warning") {
			t.Fatalf("atask %s: a refusal also warned: %s", strings.Join(args, " "), msg)
		}
	}

	out, errOut, code := h.run("", env, "ls", "--all")
	if code != 0 || !strings.Contains(out, "real item") || !strings.Contains(errOut, "warning: read ") {
		t.Fatalf("ls: exit %d\n%s%s", code, out, errOut)
	}

	// What is not refused: --db, ATASK_DB of the cwd's own workspace, and a
	// cwd with no workspace of its own.
	h.mustRun("--db", realWS, "add", "explicit")
	if _, errOut, code := h.run("", map[string]string{"ATASK_DB": h.workspace()}, "add", "own"); code != 0 || errOut != "" {
		t.Fatalf("add with ATASK_DB of the cwd's workspace: exit %d %s", code, errOut)
	}
	h.cwd = h.mkdir("plain")
	if _, errOut, code := h.run("", env, "add", "plain"); code != 0 || errOut != "" {
		t.Fatalf("add from a cwd without a workspace: exit %d %s", code, errOut)
	}
	if got := h.mustRun("--db", realWS, "ls", "--all"); !strings.Contains(got, "explicit") || !strings.Contains(got, "plain") || strings.Contains(got, "demo") {
		t.Fatalf("real database:\n%s", got)
	}
}
