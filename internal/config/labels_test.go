package config

import (
	"reflect"
	"strings"
	"testing"
)

const labelsExample = `
[post]
start = { status = "done" }

[policy]
guard_labels = ["feature"]

[labels]
how_to_add = "ask the lead"

[labels.names]
kaizen = { desc = "a note on the way of working", by = "lead" }
"判断" = { desc = "needs a decision" }
start  = { desc = "the session started" }

[[labels.groups]]
name     = "repo"
desc     = "the repository"
by       = "lead"
register = ["lead", "designer", "lead"]

[labels.deny]
backlog = "use -s backlog"
"後で"  = ""
`

func TestParseLabels(t *testing.T) {
	cfg := mustParse(t, labelsExample)
	l := cfg.Labels
	if l == nil {
		t.Fatal("no [labels]")
	}
	if l.HowToAdd != "ask the lead" {
		t.Errorf("how_to_add = %q", l.HowToAdd)
	}
	wantNames := []LabelName{{"kaizen", "a note on the way of working", "lead"}, {"判断", "needs a decision", ""}, {"start", "the session started", ""}}
	if !reflect.DeepEqual(l.Names, wantNames) {
		t.Errorf("names = %+v", l.Names)
	}
	if g, ok := l.Group("repo"); !ok || !reflect.DeepEqual(g.Register, []string{"lead", "designer"}) || g.By != "lead" {
		t.Errorf("group = %+v", g)
	}
	if !reflect.DeepEqual(l.Deny, []LabelDeny{{"backlog", "use -s backlog"}, {"後で", ""}}) {
		t.Errorf("deny = %+v", l.Deny)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings: %v", cfg.Warnings)
	}

	var back Config = Default()
	if err := Parse(cfg.Encode(), &back); err != nil {
		t.Fatalf("%v\n%s", err, cfg.Encode())
	}
	if !reflect.DeepEqual(back.Labels, cfg.Labels) {
		t.Fatalf("round trip differs:\n%+v\n%+v\n%s", cfg.Labels, back.Labels, cfg.Encode())
	}
	if strings.Contains(Default().Encode(), "[labels]") {
		t.Error("the defaults write [labels]")
	}
	if Default().Labels != nil || mustParse(t, "[status.x]\nkind = \"parked\"\ndesc = \"x\"\n").Labels != nil {
		t.Error("no [labels] must mean no limits")
	}
	if c := mustParse(t, "[labels]\n"); c.Labels == nil || len(c.Labels.Names) != 0 {
		t.Errorf("an empty [labels] = %+v", c.Labels)
	}
	if c := mustParse(t, "[labels.names]\nx = { desc = \"y\", bye = \"z\" }\n"); len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "bye") {
		t.Errorf("a typo is not reported: %v", c.Warnings)
	}
}

func TestJudgeLabel(t *testing.T) {
	cfg := mustParse(t, labelsExample)
	reg := map[string]Registered{"atask": {Group: "repo", Desc: "atask itself"}, "old": {Group: "gone", Desc: "was a series"}}
	for _, tc := range []struct {
		name, verdict, desc string
	}{
		{"kaizen", "names", "a note on the way of working"},
		{"atask", "group:repo", "atask itself"},
		{"start", "post", "the session started"},
		{"feature", "guard", descGuard},
		{"keep", "keep", descKeep},
		{"backlog", "deny", ""},
		{"old", "not allowed", "was a series"},
		{"other", "not allowed", ""},
	} {
		got := cfg.JudgeLabel(tc.name, reg)
		if got.Verdict() != tc.verdict || got.Desc != tc.desc {
			t.Errorf("%s: %s %q, want %s %q", tc.name, got.Verdict(), got.Desc, tc.verdict, tc.desc)
		}
		if got.Allowed() != (tc.verdict != "deny" && tc.verdict != "not allowed") {
			t.Errorf("%s: allowed = %v", tc.name, got.Allowed())
		}
	}
	def := Default()
	for name, want := range map[string]LabelKind{"anything": LabelAny, "start": LabelPost, "keep": LabelKeep, "atask": LabelAny} {
		if got := def.JudgeLabel(name, reg); got.Kind != want || !got.Allowed() {
			t.Errorf("without [labels], %s: %+v", name, got)
		}
	}
}

func TestSimilarLabels(t *testing.T) {
	all := []string{"kaizen", "configs", "game.example.com", "game", "判断", "atask"}
	for in, want := range map[string]string{
		"kaizn":   "kaizen",
		"config":  "configs",
		"games":   "game",
		"x":       "",
		"ab":      "",
		"example": "game.example.com",
		"a":       "",
		"at":      "",
		"ask":     "atask",
	} {
		if got := strings.Join(SimilarLabels(in, all), " "); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestTemplateLabelsExample(t *testing.T) {
	uncommented := strings.ReplaceAll(Template, "\n# ", "\n")
	start := strings.Index(uncommented, "\n[labels]\n")
	if start < 0 {
		t.Fatal("the template has no [labels] example")
	}
	block, _, _ := strings.Cut(uncommented[start:], "\n\n")
	cfg := mustParse(t, block)
	if cfg.Labels == nil || len(cfg.Labels.Names) != 1 || len(cfg.Labels.Groups) != 1 || len(cfg.Labels.Deny) != 1 {
		t.Fatalf("labels = %+v", cfg.Labels)
	}
}
