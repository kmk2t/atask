package item

import (
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
)

func parse(t *testing.T, data string) config.Config {
	t.Helper()
	cfg := config.Default()
	if err := config.Parse(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestPolicy(t *testing.T) {
	cfg := parse(t, `
[identity]
default_role = "lead"
[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]
[policy.roles.designer]
deny = ["edit", "done", "cancel", "reopen"]
[policy.roles.guest]
deny = ["*"]
ask  = "ask the lead"
`)
	allowed := map[string]string{
		"worker":   "post comment keep-open report",
		"designer": "add post comment keep-open report",
		"guest":    "",
		"lead":     strings.Join(config.Ops, " "),
		"stranger": strings.Join(config.Ops, " "), // roles that are not listed may do everything
	}
	for role, want := range allowed {
		var got []string
		for _, op := range config.Ops {
			if Allowed(cfg, role, op) {
				got = append(got, op)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s may do %q, want %q", role, strings.Join(got, " "), want)
		}
	}
	if err := Check(cfg, "worker", config.OpPost); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ role, op, hint string }{
		{"worker", config.OpDone, "ask someone with role lead to do it"},
		{"worker", config.OpAdd, "ask someone with role lead or designer to do it"},
		{"guest", config.OpComment, "ask the lead"},
	}
	for _, c := range cases {
		err := Check(cfg, c.role, c.op)
		if errs.CodeOf(err) != errs.Policy || errs.HintOf(err) != c.hint {
			t.Errorf("%s %s: %v (code %d, hint %q)", c.role, c.op, err, errs.CodeOf(err), errs.HintOf(err))
		}
	}
	// Nobody may: the hint points at the config.
	all := parse(t, "[policy.roles.human]\ndeny = [\"done\"]\n")
	if err := Check(all, "human", config.OpDone); !strings.Contains(errs.HintOf(err), "change [policy]") {
		t.Errorf("hint = %q", errs.HintOf(err))
	}
}

func TestLabels(t *testing.T) {
	got, err := ParseLabels([]string{"docs, review", "", "team,docs"})
	if err != nil || strings.Join(got, " ") != "docs review team docs" {
		t.Fatalf("ParseLabels = %v, %v", got, err)
	}
	if _, err := ParseLabels([]string{"ok,@bad"}); errs.CodeOf(err) != errs.Usage || err == nil {
		t.Fatalf("ParseLabels(@bad) = %v", err)
	}
	if got := strings.Join(AddLabels([]string{"b", "a"}, []string{"c", "a"}), " "); got != "a b c" {
		t.Errorf("AddLabels = %q", got)
	}
	if got := strings.Join(RemoveLabels([]string{"a", "b", "c"}, []string{"b", "x"}), " "); got != "a c" {
		t.Errorf("RemoveLabels = %q", got)
	}
	if got := AddLabels(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("AddLabels(nil, nil) = %#v, want an empty list", got)
	}
}

func TestResolveThread(t *testing.T) {
	cfg := parse(t, `
[[thread.rules]]
pattern  = "^~/src/(?P<repo>[^/]+)/(?P<task>[^/]+)"
template = "{repo}__{task}"
`)
	in := ThreadInput{Flag: "flag", Env: map[string]string{"ATASK_THREAD": "env"}, Cwd: "/h/u/src/app/fix", Home: "/h/u"}
	for _, want := range []string{"flag", "env", "app__fix"} {
		got, err := ResolveThread(cfg, in)
		if err != nil || got != want {
			t.Fatalf("ResolveThread = %q, %v; want %q", got, err, want)
		}
		if want == "flag" {
			in.Flag = ""
		} else {
			in.Env = nil
		}
	}
	in.Cwd = "/elsewhere"
	if _, err := ResolveThread(cfg, in); errs.CodeOf(err) != errs.Usage || !strings.Contains(errs.HintOf(err), "ATASK_THREAD") {
		t.Fatalf("no match: %v", err)
	}
}
