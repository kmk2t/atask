package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func statusList(cfg Config) string {
	var b []string
	for _, s := range cfg.Statuses {
		b = append(b, s.Name+"="+string(s.Kind))
	}
	return strings.Join(b, " ")
}

const builtinList = "open=built-in waiting=built-in review=built-in done=built-in cancelled=built-in"

func TestDefaultStatuses(t *testing.T) {
	cfg := Default()
	if got := statusList(cfg); got != builtinList {
		t.Fatalf("statuses = %q", got)
	}
	for _, s := range cfg.Statuses {
		if s.Desc == "" || s.Parked() {
			t.Errorf("%+v", s)
		}
	}
	if cfg.HasStatus("backlog") || !cfg.HasStatus("review") {
		t.Fatal("HasStatus")
	}
}

func TestParseStatuses(t *testing.T) {
	cfg := mustParse(t, `
[post]
later = { status = "blocked" }

[status.blocked]
kind = "parked"
desc = "waits for another item"

[status.open]
desc = "やること"

[status.backlog]
kind = "parked"
desc = "not now"
`)
	if got := statusList(cfg); got != builtinList+" blocked=parked backlog=parked" {
		t.Fatalf("statuses = %q", got)
	}
	if s, ok := cfg.Status("open"); !ok || s.Desc != "やること" || s.Kind != KindBuiltIn {
		t.Fatalf("open = %+v", s)
	}
	if s, ok := cfg.Status("backlog"); !ok || !s.Parked() || s.Desc != "not now" {
		t.Fatalf("backlog = %+v", s)
	}
	if s, _ := cfg.Status("waiting"); s.Desc != builtinDesc["waiting"] {
		t.Fatalf("waiting keeps the default description: %+v", s)
	}
	if got := strings.Join(cfg.StatusNames(), ","); got != "open,waiting,review,done,cancelled,blocked,backlog" {
		t.Fatalf("names = %q", got)
	}
	if p, _ := cfg.Preset("later"); p.Status != "blocked" || p.Awaits() {
		t.Fatalf("preset = %+v", p)
	}
	back := Default()
	if err := Parse(cfg.Encode(), &back); err != nil {
		t.Fatalf("%v\n%s", err, cfg.Encode())
	}
	if !reflect.DeepEqual(cfg, back) {
		t.Fatalf("round trip differs:\n%+v\n%+v\n%s", cfg, back, cfg.Encode())
	}
	if !strings.Contains(cfg.Encode(), "\n[status.backlog]\nkind = \"parked\"\ndesc = \"not now\"\n") {
		t.Fatalf("Encode:\n%s", cfg.Encode())
	}
}

func TestParseStatusErrors(t *testing.T) {
	cases := map[string]string{
		"kind on a built-in status":     "[status.open]\nkind = \"parked\"\ndesc = \"x\"",
		"added status without desc":     "[status.backlog]\nkind = \"parked\"",
		"added status with empty desc":  "[status.backlog]\nkind = \"parked\"\ndesc = \" \"",
		"added status without kind":     "[status.backlog]\ndesc = \"x\"",
		"kind other than parked":        "[status.backlog]\nkind = \"active\"\ndesc = \"x\"",
		"name with a space":             "[status.\"two words\"]\nkind = \"parked\"\ndesc = \"x\"",
		"name with a comma":             "[status.\"a,b\"]\nkind = \"parked\"\ndesc = \"x\"",
		"name starting with +":          "[status.\"+x\"]\nkind = \"parked\"\ndesc = \"x\"",
		"name too long":                 "[status." + strings.Repeat("a", MaxLabelLen+1) + "]\nkind = \"parked\"\ndesc = \"x\"",
		"name the web filter uses":      "[status.all]\nkind = \"parked\"\ndesc = \"x\"",
		"preset with an unknown status": "[post]\nlater = { status = \"backlog\" }",
	}
	for name, data := range cases {
		cfg := Default()
		if err := Parse(data, &cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTemplateStatusExample(t *testing.T) {
	uncommented := strings.ReplaceAll(Template, "\n# ", "\n")
	start := strings.Index(uncommented, "\n[status.open]\n")
	end := strings.Index(uncommented, "\nOperations each role")
	if start < 0 || end < start {
		t.Fatal("the template has no [status] example")
	}
	cfg := mustParse(t, uncommented[start:end])
	if got := statusList(cfg); got != builtinList+" backlog=parked" {
		t.Fatalf("statuses = %q", got)
	}
	if s, _ := cfg.Status("open"); s.Desc != builtinDesc["open"] {
		t.Fatalf("the template's description of open is not the default: %q", s.Desc)
	}
}

func TestDocsQuoteBuiltinDescriptions(t *testing.T) {
	for _, lang := range []string{"en", "ja"} {
		path := filepath.Join("..", "..", "docs", lang, "items.md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range BuiltinStatuses {
			if row := "| `" + name + "` | " + builtinDesc[name] + " |"; !strings.Contains(string(data), row) {
				t.Errorf("%s has no row %q", path, row)
			}
		}
	}
}
