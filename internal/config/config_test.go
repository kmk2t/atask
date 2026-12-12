package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, data string) Config {
	t.Helper()
	cfg := Default()
	if err := Parse(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func presets(cfg Config) string {
	var b []string
	for _, p := range cfg.Post {
		s := p.Name + "=" + p.Status
		if p.Assignee != "" {
			s += "@" + p.Assignee
		}
		b = append(b, s)
	}
	return strings.Join(b, " ")
}

const defaultPresets = "start=done decision=done question=waiting request=waiting blocker=waiting done=review"

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	cfg, exists, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil || exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
	if cfg.Identity.RoleEnv != "ATASK_ROLE" || cfg.Identity.DefaultRole != "human" || cfg.Thread.Env != "ATASK_THREAD" {
		t.Fatalf("defaults = %+v", cfg)
	}
	if got := presets(cfg); got != defaultPresets {
		t.Fatalf("presets = %q", got)
	}
	if got := strings.Join(cfg.AwaitingNames(), " "); got != "question request blocker done" {
		t.Fatalf("awaiting = %q", got)
	}
	if len(cfg.Policy.Roles) != 0 {
		t.Fatalf("policy = %+v", cfg.Policy)
	}
}

func TestInitTemplateKeepsDefaults(t *testing.T) {
	if got, want := mustParse(t, Template), mustParse(t, ""); !reflect.DeepEqual(got, want) {
		t.Fatalf("the template changes the defaults:\n%+v\n%+v", got, want)
	}
	// What the template shows commented out is the defaults.
	uncommented := strings.ReplaceAll(Template, "\n# ", "\n")
	if got := presets(mustParse(t, uncommented[strings.Index(uncommented, "\n[post]\n"):strings.Index(uncommented, "\nStatuses. The five")])); got != defaultPresets {
		t.Fatalf("the template's [post] = %q", got)
	}
}

func TestParseOverridesOnlyGivenKeys(t *testing.T) {
	cfg := mustParse(t, `
[identity]
default_role = "lead"

[[thread.rules]]
pattern  = "^~/work/(?P<repo>[^/]+)/(?P<task>[^/]+)"
template = "{repo}__{task}"

[some_later_section]
key = 1
`)
	if cfg.Identity.RoleEnv != "ATASK_ROLE" || cfg.Identity.DefaultRole != "lead" || cfg.Thread.Env != "ATASK_THREAD" {
		t.Fatalf("identity/thread = %+v %+v", cfg.Identity, cfg.Thread)
	}
	if len(cfg.Thread.Rules) != 1 || cfg.Thread.Rules[0].Regexp() == nil {
		t.Fatalf("rules = %+v", cfg.Thread.Rules)
	}
	if got := presets(cfg); got != defaultPresets {
		t.Fatalf("presets = %q", got)
	}
}

// [post] replaces the built-in presets as a whole and keeps the file's order.
func TestParsePost(t *testing.T) {
	cfg := mustParse(t, `
[post]
question = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }
note     = { status = "done" }

[post.ask]
status = "waiting"
`)
	if got := presets(cfg); got != "question=waiting@lead done=review@lead note=done ask=waiting" {
		t.Fatalf("presets = %q", got)
	}
	if got := strings.Join(cfg.AwaitingNames(), " "); got != "question done ask" {
		t.Fatalf("awaiting = %q", got)
	}
	if p, ok := cfg.Preset("done"); !ok || p.Assignee != "lead" {
		t.Fatalf("Preset(done) = %+v %v", p, ok)
	}
	if _, ok := cfg.Preset("start"); ok {
		t.Fatal("start is still a preset")
	}
	if got := presets(mustParse(t, "[post]\n")); got != "" {
		t.Fatalf("an empty [post] gives %q", got)
	}
}

// The 0.x form: [inbox] kinds and the old operation names are read as the
// current ones; sections that are gone are skipped.
func TestParseLegacy(t *testing.T) {
	cfg := mustParse(t, `
[inbox]
kinds = [
  { name = "start",    awaits_reply = false },
  { name = "question", awaits_reply = true },
  { name = "done",     awaits_reply = true },
  { name = "answer",   awaits_reply = false },
]

[policy.roles.worker]
deny = ["entry.resolve", "entry.close", "todo.*", "ticket.status", "ticket.sync"]
ask  = "ask the lead"

[policy.roles.designer]
deny = ["entry.resolve", "entry.close", "todo.*", "ticket.status:doing,review,done,cancelled"]

[policy.roles.reader]
deny = ["entry.post", "entry.reopen", "thread.keep-open", "todo.add", "todo.set", "todo.done", "todo.cancel", "todo.merge", "ticket.*"]

[policy.roles.none]
deny = ["ticket.gate", "ticket.link"]

[ticket]
block_line_prefixes = ["Blocked by:"]

[history]
mode = "git"

[messages]
lang = "ja"

[import.todo]
strike = false
`)
	if got := presets(cfg); got != "start=done question=waiting done=review answer=done" {
		t.Fatalf("presets = %q", got)
	}
	want := map[string]string{
		"worker":   "done add edit cancel reopen",
		"designer": "done add edit cancel reopen",
		"reader":   "post reopen keep-open add edit done cancel",
		"none":     "",
	}
	for role, deny := range want {
		if got := strings.Join(cfg.Policy.Roles[role].Deny, " "); got != deny {
			t.Errorf("%s: deny = %q, want %q", role, got, deny)
		}
	}
	if cfg.Policy.Roles["worker"].Ask != "ask the lead" {
		t.Errorf("ask = %q", cfg.Policy.Roles["worker"].Ask)
	}
	// [post] wins when a file has both forms.
	both := mustParse(t, "[post]\nnote = { status = \"done\" }\n[inbox]\nkinds = [{ name = \"x\", awaits_reply = true }]\n")
	if got := presets(both); got != "note=done" {
		t.Fatalf("with both forms: %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"not toml":                   "= 1",
		"empty default role":         "[identity]\ndefault_role = \"\"",
		"rule without template":      "[[thread.rules]]\npattern = \"x\"",
		"bad regexp":                 "[[thread.rules]]\npattern = \"(\"\ntemplate = \"x\"",
		"unknown group in template":  "[[thread.rules]]\npattern = \"^(?P<a>x)\"\ntemplate = \"{b}\"",
		"unknown status":             "[post]\nask = { status = \"asking\" }",
		"no status":                  "[post]\nask = { assignee = \"lead\" }",
		"preset is not a label":      "[post]\n\"two words\" = { status = \"done\" }",
		"preset named keep":          "[post]\nkeep = { status = \"open\" }",
		"assignee with a tab":        "[post]\nask = { status = \"waiting\", assignee = \"a\\tb\" }",
		"unknown operation":          "[policy.roles.worker]\ndeny = [\"finish\"]",
		"typo in an old operation":   "[policy.roles.worker]\ndeny = [\"todo.ad\"]",
		"operation with an argument": "[policy.roles.worker]\ndeny = [\"done:1\"]",
		"guard label with a space":   "[policy]\nguard_labels = [\"two words\"]",
		"empty guard label":          "[policy]\nguard_labels = [\"\"]",
	}
	for name, data := range cases {
		cfg := Default()
		if err := Parse(data, &cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	for _, data := range []string{"[policy.roles.w]\ndeny = [\"*\"]", "[policy.roles.w]\ndeny = [\"add\", \"post\", \"edit\", \"done\", \"cancel\", \"reopen\", \"comment\", \"keep-open\"]"} {
		cfg := Default()
		if err := Parse(data, &cfg); err != nil {
			t.Errorf("%q: %v", data, err)
		}
	}
}

func TestThreadRules(t *testing.T) {
	cfg := mustParse(t, `
[[thread.rules]]
pattern  = "^~/notes/(?:\\d{4}-\\d{2}-\\d{2}/)?(?P<task>[^/]+)"
template = "notes__{task}"
[[thread.rules]]
pattern  = "^~/src/(?P<repo>[^/]+)/(?P<task>[^/]+)"
template = "{repo}__{task}"
`)
	apply := func(path string) string {
		for _, r := range cfg.Thread.Rules {
			if name, ok := r.Apply(path); ok {
				return name
			}
		}
		return ""
	}
	cases := map[string]string{
		"~/src/app/fix-login":          "app__fix-login",
		"~/src/app/fix-login/internal": "app__fix-login",
		"~/notes/2026-01-02/write-up":  "notes__write-up",
		"~/notes/plain":                "notes__plain",
		"~/src/app":                    "",
		"/elsewhere":                   "",
	}
	for path, want := range cases {
		if got := apply(path); got != want {
			t.Errorf("%s → %q, want %q", path, got, want)
		}
	}
}

func TestTildePath(t *testing.T) {
	cases := [][3]string{
		{"/h/u/work/x", "/h/u", "~/work/x"},
		{"/h/u", "/h/u", "~"},
		{"/h/u2/x", "/h/u", "/h/u2/x"},
		{"/h/u/x", "", "/h/u/x"},
		{"/h/u/x", "/h/u/", "~/x"},
	}
	for _, c := range cases {
		if got := TildePath(c[0], c[1]); got != c[2] {
			t.Errorf("TildePath(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestCheckLabel(t *testing.T) {
	for _, ok := range []string{"docs", "question", "web-2", "日本語", strings.Repeat("x", 40)} {
		if err := CheckLabel(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "two words", "a,b", "-x", "+x", "@x", "a\tb", strings.Repeat("x", 41)} {
		if err := CheckLabel(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// Encode writes the current form; reading it back gives the same config.
func TestEncodeRoundTrip(t *testing.T) {
	cfg := mustParse(t, `
[identity]
role_env = "MY_ROLE"

[thread]
env = ""
[[thread.rules]]
pattern  = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'
template = "{repo}__{task}"

[inbox]
kinds = [{ name = "ask", awaits_reply = true }, { name = "日本語", awaits_reply = false }]

[policy.roles.worker]
deny = ["entry.resolve", "todo.*"]
ask  = "say \"please\"\nto the lead"

[policy.roles."two words"]
deny = ["*"]
`)
	text := cfg.Encode()
	for _, gone := range []string{"inbox", "entry.", "todo."} {
		if strings.Contains(text, gone) {
			t.Errorf("Encode still writes %q:\n%s", gone, text)
		}
	}
	back := Default()
	if err := Parse(text, &back); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if !reflect.DeepEqual(cfg, back) {
		t.Fatalf("round trip differs:\n%+v\n%+v\n%s", cfg, back, text)
	}
	def := Default()
	if err := Parse(Default().Encode(), &def); err != nil || presets(def) != defaultPresets {
		t.Fatalf("defaults do not round-trip: %v %q", err, presets(def))
	}
}

func TestOutbound(t *testing.T) {
	if o := Default().Outbound; len(o.Words)+len(o.Patterns)+len(o.ExemptRepos)+len(o.SkipTools) != 0 || o.AlwaysWordsFile != "" {
		t.Fatalf("default outbound = %+v", o)
	}
	cfg := mustParse(t, `
[outbound]
words        = ["~/work/", "日本語の言葉"]
patterns     = ['kaizen *#?[0-9]+']
exempt_repos = ["me/handbook"]
skip_tools   = ['^mcp__playwright__']
always_words_file = "~/.config/atask/outbound-always.txt"
`)
	want := Outbound{Words: []string{"~/work/", "日本語の言葉"}, Patterns: []string{"kaizen *#?[0-9]+"},
		ExemptRepos: []string{"me/handbook"}, SkipTools: []string{"^mcp__playwright__"},
		AlwaysWordsFile: "~/.config/atask/outbound-always.txt"}
	if !reflect.DeepEqual(cfg.Outbound, want) {
		t.Fatalf("outbound = %+v", cfg.Outbound)
	}
	if len(cfg.Warnings) != 0 {
		t.Fatalf("warnings = %v", cfg.Warnings)
	}
	back := Default()
	if err := Parse(cfg.Encode(), &back); err != nil || !reflect.DeepEqual(back.Outbound, want) {
		t.Fatalf("round trip: %v %+v\n%s", err, back.Outbound, cfg.Encode())
	}
	if strings.Contains(Default().Encode(), "[outbound]") {
		t.Fatal("an empty [outbound] is written")
	}
	for _, bad := range []struct{ data, msg string }{
		{"[outbound]\nwords = [\"  \"]\n", "outbound.words[0]"},
		{"[outbound]\npatterns = [\"(\"]\n", "outbound.patterns[0]"},
		{"[outbound]\npatterns = ['(?i)herd']\n", "not a POSIX extended regular expression"},
		{"[outbound]\npatterns = ['\\d+']\n", "not a POSIX extended regular expression"},
		{"[outbound]\nskip_tools = ['\\bx']\n", "outbound.skip_tools[0]"},
		{"[outbound]\nexempt_repos = [\"handbook\"]\n", "outbound.exempt_repos[0]: must be owner/repo"},
		{"[outbound]\nalways_words_file = \"always.txt\"\n", "outbound.always_words_file: must be an absolute path or start with ~/"},
		{"[outbound]\nalways_words_file = \"~always.txt\"\n", "outbound.always_words_file"},
	} {
		c := Default()
		if err := Parse(bad.data, &c); err == nil || !strings.Contains(err.Error(), bad.msg) {
			t.Errorf("%q: err = %v, want %q", bad.data, err, bad.msg)
		}
	}
}
