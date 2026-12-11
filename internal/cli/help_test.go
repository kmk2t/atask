package cli

import (
	"strings"
	"testing"
)

// The help says what the commands do: these tests keep the two together.

func TestGlobalHelpFlagPrintsHelp(t *testing.T) {
	h := newHarness(t)
	for _, flag := range []string{"-h", "--help"} {
		out, errOut, code := h.run("", nil, flag)
		if code != 0 || errOut != "" {
			t.Fatalf("atask %s: exit %d, stderr %q", flag, code, errOut)
		}
		if !strings.Contains(out, "Exit codes:") || !strings.Contains(out, "atask add <title>") {
			t.Errorf("atask %s printed %q", flag, out)
		}
	}
}

func TestAwaitingHelpMatchesOutput(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("post", "question", "which?", "--thread", "t1")
	if got := h.mustRun("awaiting", "t1"); got != "question\n" {
		t.Errorf("text output %q: the help says the name only", got)
	}
	if got := h.mustRun("--format", "tsv", "awaiting", "t1"); got != "question\t1\n" {
		t.Errorf("tsv output %q", got)
	}
	help := h.mustRun("help")
	if !strings.Contains(help, "--format tsv adds the number") || strings.Contains(help, "name<TAB>number when") {
		t.Errorf("help does not describe awaiting as it behaves:\n%s", help)
	}
}

func TestPostHelpListsReplyTo(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{"help"}, {"post", "-h"}} {
		if out := h.mustRun(args...); !strings.Contains(out, "--reply-to <n>") {
			t.Errorf("atask %v does not mention --reply-to:\n%s", args, out)
		}
	}
	// and the flag does what the line says
	h.mustRun("init")
	h.mustRun("add", "first")
	h.mustRun("post", "done", "again", "--thread", "t1", "--reply-to", "1")
	if got := h.mustRun("show", "2"); !strings.Contains(got, "→ atask-1") {
		t.Errorf("--reply-to did not add the reference:\n%s", got)
	}
}

func TestCommandHelpDescribesFlags(t *testing.T) {
	h := newHarness(t)
	out := h.mustRun("done", "-h")
	for _, want := range []string{"Usage: atask done", "Flags:", "-m, --note", "the note"} {
		if !strings.Contains(out, want) {
			t.Errorf("atask done -h lacks %q:\n%s", want, out)
		}
	}
	// one line per flag, not one per name
	if n := strings.Count(out, "--note"); n != 1 {
		t.Errorf("--note appears %d times:\n%s", n, out)
	}
	out = h.mustRun("add", "--help")
	for _, want := range []string{"-s, --status", "-l, --label", "--thread", "--body-file"} {
		if !strings.Contains(out, want) {
			t.Errorf("atask add --help lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "--db") || strings.Contains(out, "--format") {
		t.Errorf("global flags are listed per command:\n%s", out)
	}
}

// done and cancel switch a finished item to the other end; the help says so.
func TestDoneCancelledSwitchMatchesHelp(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "x")
	h.mustRun("cancel", "1", "-m", "no")
	h.mustRun("done", "1", "-m", "after all")
	if got := h.mustRun("show", "1"); !strings.Contains(got, "[done]") {
		t.Errorf("done on a cancelled item:\n%s", got)
	}
	h.mustRun("cancel", "1", "-m", "again")
	if got := h.mustRun("show", "1"); !strings.Contains(got, "[cancelled]") {
		t.Errorf("cancel on a done item:\n%s", got)
	}
	help := h.mustRun("help")
	for _, want := range []string{"cancelled: becomes done", "done: becomes cancelled"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

// A key this version does not know is reported, not silently ignored; the
// command still runs with the rest of the config.
func TestUnknownConfigKeyWarns(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig("[policy.role.worker]\ndeny = [\"add\"]\n\n[identity]\ndefault_rol = \"x\"\n")
	out, errOut, code := h.run("", nil, "add", "still works")
	if code != 0 || out != "1\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, want := range []string{`"policy.role.worker"`, `"identity.default_rol"`, "warning"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	// 0.x sections stay quiet, and a clean file warns about nothing
	h.writeConfig("[ticket]\nx = 1\n\n[policy.roles.worker]\ndeny = [\"add\"]\n")
	if _, errOut, code := h.run("", nil, "ls"); code != 0 || errOut != "" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// A role name that is one typo away from a configured role is reported; a
// role that is simply not listed (the lead) is not.
func TestRoleTypoWarns(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig("[policy.roles.worker]\ndeny = [\"add\"]\n")
	_, errOut, code := h.run("", map[string]string{"ATASK_ROLE": "wroker"}, "add", "x")
	if code != 0 || !strings.Contains(errOut, `did you mean "worker"`) {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	for _, role := range []string{"lead", "worker"} {
		if _, errOut, code := h.run("", map[string]string{"ATASK_ROLE": role}, "ls"); errOut != "" {
			t.Errorf("role %s: exit %d, stderr %q", role, code, errOut)
		}
	}
}
