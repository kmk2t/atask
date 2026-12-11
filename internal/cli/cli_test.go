package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite golden files")

// harness runs the CLI with a fixed clock, a chosen cwd and an explicit
// environment. Nothing is read from the real environment.
type harness struct {
	t     *testing.T
	root  string // temporary root, shown as $ROOT in golden output
	home  string
	cwd   string
	env   map[string]string
	clock time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	// Resolve symlinks (e.g. /var -> /private/var) so paths are stable.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t:     t,
		root:  root,
		home:  filepath.Join(root, "homedir"),
		clock: time.Date(2026, 1, 2, 3, 4, 0, 0, time.FixedZone("", 9*3600)),
	}
	h.cwd = filepath.Join(h.home, "proj")
	if err := os.MkdirAll(h.cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	h.env = map[string]string{"HOME": h.home}
	return h
}

// app has a clock that moves one minute every time it is read.
func (h *harness) app() *App {
	return &App{
		Now: func() time.Time {
			h.clock = h.clock.Add(time.Minute)
			return h.clock
		},
		Getwd: func() (string, error) { return h.cwd, nil },
	}
}

// run executes one command; extraEnv entries are added for this call only.
func (h *harness) run(stdin string, extraEnv map[string]string, args ...string) (string, string, int) {
	env := map[string]string{}
	for k, v := range h.env {
		env[k] = v
	}
	for k, v := range extraEnv {
		env[k] = v
	}
	var out, errb bytes.Buffer
	code := h.app().Run(args, env, strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), code
}

func (h *harness) mustRun(args ...string) string {
	h.t.Helper()
	out, errOut, code := h.run("", nil, args...)
	if code != 0 {
		h.t.Fatalf("atask %s: exit %d\n%s", strings.Join(args, " "), code, errOut)
	}
	if errOut != "" {
		h.t.Fatalf("atask %s: stderr %q", strings.Join(args, " "), errOut)
	}
	return out
}

// fails runs a command that must exit with the code and returns its stderr.
func (h *harness) fails(code int, env map[string]string, args ...string) string {
	h.t.Helper()
	out, errOut, got := h.run("", env, args...)
	if got != code {
		h.t.Fatalf("atask %s: exit %d, want %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), got, code, out, errOut)
	}
	return errOut
}

func (h *harness) mkdir(rel string) string {
	h.t.Helper()
	p := filepath.Join(h.root, rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *harness) workspace() string { return filepath.Join(h.cwd, ".atask") }

func (h *harness) writeConfig(text string) {
	h.t.Helper()
	writeFile(h.t, filepath.Join(h.workspace(), "config.toml"), text)
}

func writeFile(tb testing.TB, path, text string) {
	tb.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		tb.Fatal(err)
	}
}

// transcript records commands and their results for a golden file.
type transcript struct {
	h *harness
	b strings.Builder
}

type step struct {
	args  []string
	stdin string
	env   map[string]string
	cwd   string
}

func (tr *transcript) do(s step) {
	if s.cwd != "" {
		tr.h.cwd = s.cwd
	}
	cmd := "atask " + strings.Join(quoteAll(s.args), " ")
	if len(s.env) > 0 {
		var kv []string
		for k, v := range s.env {
			kv = append(kv, k+"="+v)
		}
		sort.Strings(kv)
		cmd = strings.Join(kv, " ") + " " + cmd
	}
	out, errOut, code := tr.h.run(s.stdin, s.env, s.args...)
	fmt.Fprintf(&tr.b, "$ %s\n", cmd)
	if s.stdin != "" {
		fmt.Fprintf(&tr.b, "< %s\n", strings.ReplaceAll(strings.TrimRight(s.stdin, "\n"), "\n", "\n< "))
	}
	tr.b.WriteString(out)
	for _, l := range strings.SplitAfter(errOut, "\n") {
		if l != "" {
			tr.b.WriteString("! " + l)
		}
	}
	if code != 0 {
		fmt.Fprintf(&tr.b, "[exit %d]\n", code)
	}
	tr.b.WriteString("\n")
}

func (tr *transcript) run(steps []step) {
	for _, s := range steps {
		tr.do(s)
	}
}

func (tr *transcript) check(name string) {
	tr.h.t.Helper()
	got := strings.ReplaceAll(tr.b.String(), tr.h.root, "$ROOT")
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			tr.h.t.Fatal(err)
		}
		writeFile(tr.h.t, path, got)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		tr.h.t.Fatalf("%v (run `go test ./internal/cli -update` to create it)", err)
	}
	if got != string(want) {
		tr.h.t.Errorf("output differs from %s (run with -update to accept):\n%s", path, got)
	}
}

func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			a = fmt.Sprintf("%q", a)
		}
		out[i] = a
	}
	return out
}

func a(args ...string) step { return step{args: args} }

// TestGoldenItems walks through the six everyday commands with the default config.
func TestGoldenItems(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	long := strings.Repeat("あいうえお", 13) // 65 characters
	tr.run([]step{
		a("init"),
		a("ls"),
		a("add", "Write the release notes", "-l", "docs", "-a", "alice", "-p", "1"),
		a("add", "Update the CI image", "-a", "bob"),
		{args: []string{"add", "Plan the offsite", "--body-file", "-", "-l", "team,planning", "-l", "docs"}, stdin: "- where\n- when\n"},
		a("add", "Fix the login bug", "-p", "3", "-s", "waiting", "-a", "carol", "--thread", "web__login", "-b", "needs a decision"),
		a("add", "Old report", "-s", "done"),
		a("add", long, "-p", "2"),
		a("ls"),
		a("ls", "--format", "tsv"),
		a("ls", "-a", "bob", "--format", "json"),
		a("show", "3"),
		a("show", "3", "--format", "tsv"),
		a("show", "atask-3", "--format", "tsv"),
		a("show", "#3", "--format", "tsv"),
		// edit: one item at a time; -l adds, --unlabel removes
		a("edit", "1", "-s", "waiting", "-a", "bob"),
		a("edit", "1", "-s", "waiting", "-a", "bob"), // nothing differs: nothing is written
		a("edit", "3", "--title", "Plan the offsite (June)", "-l", "urgent", "--unlabel", "team,nope", "-p", "5"),
		a("edit", "2", "-a", "", "-b", "see the wiki", "--thread", "infra__ci"),
		a("edit", "atask-6", "-p", "0"),
		a("edit", "2"),
		a("edit", "2", "-s", "started"),
		a("edit", "2", "-l", "+bad"),
		a("edit", "2", "-p", "-1"),
		a("edit", "99", "-p", "1"),
		a("comment", "1", "Draft is in docs/notes.md"),
		{args: []string{"comment", "1", "--body-file", "-"}, stdin: "two\nlines\n", env: map[string]string{"ATASK_ROLE": "lead"}},
		a("comment", "1"),
		a("comment", "1", " "),
		a("comment", "99", "x"),
		a("comment", "atask-99", "x"),
		a("ls"),
		// done / cancel / reopen
		a("done", "1", "-m", "published"),
		a("done", "1", "-m", "again"), // already done: nothing is written, not even the note
		a("show", "1"),
		a("show", "1", "--format", "json"),
		a("done", "2"),
		a("cancel", "atask-3"),
		a("cancel", "3", "-m", "no budget"),
		a("cancel", "3", "-m", "again"),
		a("done", "3", "-m", "it happened after all"),
		a("reopen", "atask-2"),
		a("reopen", "#2"),
		a("reopen", "4"),
		a("edit", "5", "-b", "kept for the record"), // a finished item can still be edited
		a("edit", "4", "-s", "done"),
		a("edit", "4", "-s", "review"),
		a("done", "99"),
		a("done", "1", "2"),
		a("done", "x"),
		a("done", "atask-"),
		a("done", "atask-0"),
		a("done", "atask-x"),
		a("done", "pr-1"),
		// ls: filters and order
		a("ls"),
		a("ls", "--all"),
		a("ls", "--closed"),
		a("ls", "-s", "review,done"),
		a("ls", "-s", "nope"),
		a("ls", "--all", "-l", "docs"),
		a("ls", "--all", "-l", "docs,urgent"),
		a("ls", "--all", "--grep", "WIKI"),
		a("ls", "--all", "--since", "2026-01-02T03:20"),
		a("ls", "--all", "--since", "yesterday"),
		a("ls", "--thread", "web__login"),
		{args: []string{"ls", "--mine", "--all"}, env: map[string]string{"ATASK_THREAD": "infra__ci"}},
		a("ls", "--mine"),
		a("ls", "--all", "--closed"),
		a("ls", "extra"),
		a("show", "99"),
		a("add"),
		a("add", "x", "-s", "started"),
		a("add", "two\nlines"),
		a("add", "x", "-b", "a", "--body-file", "-"),
		a("ls", "--format", "xml"),
		a("frobnicate"),
		a("version"),
	})
	tr.check("items")
}

// TestGoldenPost walks through post and keep-open with the default config.
func TestGoldenPost(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	demo := map[string]string{"ATASK_THREAD": "demo"}
	tr.run([]step{
		a("init"),
		{args: []string{"post", "start", "started"}, env: demo},
		{args: []string{"post", "request", "PR 作成", "--body-file", "-"}, env: demo, stdin: "branch: feature/x\nchecked: go test\n"},
		{args: []string{"post", "decision", "name it x", "-b", "OK if nobody objects"}, env: demo},
		{args: []string{"post", "question", "which name?", "--body", "a or b"}, env: demo},
		a("post", "blocker", "cannot push", "--thread", "other"),
		{args: []string{"post", "done", "finished", "--reply-to", "atask-2"}, env: demo},
		{args: []string{"post", "done", "x", "--reply-to", "99"}, env: demo},
		a("ls"),
		a("ls", "--thread", "demo", "--all"),
		a("ls", "--thread", "demo", "--all", "--format", "tsv"),
		a("ls", "-l", "decision", "--all"),
		a("show", "2"),
		a("show", "6"),
		{args: []string{"done", "2", "-m", "approved"}, env: map[string]string{"ATASK_ROLE": "lead"}},
		a("edit", "4", "-a", "carol"),
		a("show", "2"),
		a("ls", "-s", "waiting,review"),
		{args: []string{"post", "nope", "x"}, env: demo},
		a("post", "nope", "x"),
		a("post", "question", "no thread"),
		{args: []string{"post", "question"}, env: demo},
		{args: []string{"post", "question", ""}, env: demo},
		// keep-open
		{args: []string{"keep-open", "dev server running"}, env: demo},
		{args: []string{"keep-open", "dev server running"}, env: demo},
		{args: []string{"keep-open", "dev server and a tunnel"}, env: demo},
		a("ls", "--thread", "demo"),
		a("keep-open", "--off", "--thread", "demo"),
		a("keep-open", "--off", "--thread", "demo"),
		a("keep-open", "--off", "--thread", "demo", "--format", "json"),
		a("keep-open", "again", "--thread", "demo", "--format", "json"),
		a("keep-open"),
		a("keep-open", "no thread"),
		a("ls", "--thread", "demo", "--all"),
		{args: []string{"config", "show"}, env: demo},
		// commands of other versions
		a("todo", "ls"),
		a("todo"),
		a("threads", "--open"),
		a("ticket", "next"),
		a("help"),
		a("done", "-h"),
		a("resolve", "-h"),
	})
	tr.check("post")
}

// TestGoldenPolicy: a role with a deny list, and the 0.x names resolve / close.
func TestGoldenPolicy(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[post]
question = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }
note     = { status = "done" }

[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]

[policy.roles.editor]
deny = ["done", "cancel", "reopen"]

[policy.roles.guest]
deny = ["*"]
ask  = "ask the lead"
`)
	tr := &transcript{h: h}
	as := func(role string, args ...string) step {
		return step{args: args, env: map[string]string{"ATASK_ROLE": role, "ATASK_THREAD": "web__login"}}
	}
	tr.run([]step{
		as("worker", "post", "question", "Password reset?"),
		as("worker", "post", "note", "started"),
		as("worker", "post", "start", "not a preset here"),
		as("worker", "comment", "1", "more detail"),
		as("worker", "keep-open", "dev server"),
		as("worker", "add", "x"),
		as("worker", "edit", "1", "-p", "1"),
		as("worker", "done", "1"),
		as("worker", "cancel", "1", "-m", "no"),
		as("worker", "reopen", "2"),
		as("worker", "resolve", "1", "--note", "x"),
		as("worker", "ls", "--mine", "--all"),
		// edit may not be used to get around done / cancel / reopen
		as("editor", "edit", "1", "-p", "1"),
		as("editor", "edit", "1", "-s", "done"),
		as("editor", "edit", "1", "-s", "cancelled"),
		as("editor", "edit", "2", "-s", "open"),
		as("editor", "edit", "1", "-s", "open"),
		as("guest", "post", "question", "x"),
		as("guest", "comment", "1", "x"),
		as("guest", "show", "1"),
		// the lead (no limits) answers with the 0.x names
		as("lead", "resolve", "1", "--note", "No. Leave it out.", "--if", "open"),
		as("lead", "resolve", "1", "--if", "open"),
		as("lead", "resolve", "1"),
		as("lead", "resolve", "1", "--if", "resolved"),
		as("lead", "post", "done", "Login form"),
		as("lead", "close", "4", "--note", "checked"),
		as("lead", "close", "4"),
		as("lead", "show", "1"),
		as("lead", "show", "4", "--format", "json"),
		as("lead", "config", "show"),
	})
	tr.check("policy")
}

// readmeText is what one language's part of README.md writes in its examples.
type readmeText struct {
	add, addTitle, ciTitle string
	comment, done, cancel  string
	postStart, startTitle  string
	postQuestion, question string
	questionBody           string
	postRequest, request   string
	postDone               string
	answer                 string
	keepOpen, keepReason   string
}

var readmeTexts = map[string]readmeText{
	"en": {
		add: `atask add "Write the release notes" -l docs -a alice -p 1`, addTitle: "Write the release notes", ciTitle: "Update the CI image",
		comment: `atask comment 12 "Draft is in docs/notes.md"`, done: `atask done 12 -m "published"`, cancel: `atask cancel 12 -m "not needed"`,
		postStart: `atask post start "Login form"`, startTitle: "Login form",
		postQuestion: `atask post question "Password reset in the first version?" --body-file - <<'EOF'`, question: "Password reset in the first version?",
		questionBody: "1. Include password reset? → suggested: no (there is no mail service yet)\n",
		postRequest:  `atask post request "Create the PR" -b "branch: feature/login, checked: make test"`, request: "Create the PR",
		postDone: `atask post done "Login form" -b "PR #5, merged as abc1234"`,
		answer:   `atask done 31 -m "No. Leave it out."`,
		keepOpen: `atask keep-open "dev server"`, keepReason: "dev server",
	},
	"ja": {
		add: `atask add "リリースノートを書く" -l docs -a alice -p 1`, addTitle: "リリースノートを書く", ciTitle: "CI のイメージを更新",
		comment: `atask comment 12 "下書きは docs/notes.md"`, done: `atask done 12 -m "公開した"`, cancel: `atask cancel 12 -m "不要になった"`,
		postStart: `atask post start "ログインフォーム"`, startTitle: "ログインフォーム",
		postQuestion: `atask post question "初版にパスワードリセットを含めるか" --body-file - <<'EOF'`, question: "初版にパスワードリセットを含めるか",
		questionBody: "1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）\n",
		postRequest:  `atask post request "PR 作成" -b "ブランチ: feature/login、確認: make test"`, request: "PR 作成",
		postDone: `atask post done "ログインフォーム" -b "PR #5、マージのコミット abc1234"`,
		answer:   `atask done 31 -m "含めない"`,
		keepOpen: `atask keep-open "dev サーバー"`, keepReason: "dev サーバー",
	},
}

// TestReadmeExamples is the acceptance criterion "the README examples work
// as they are with no config, and print what the README says": every command
// below is a line of README.md (the English part and the Japanese part), run
// in that order, and every line of output the README shows (after "# ") is
// what the command printed. The database is filled first so that the numbers
// are the ones the README shows (12 and 31).
func TestReadmeExamples(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	en, ja, ok := strings.Cut(string(data), "\n## 日本語\n")
	if !ok {
		t.Fatal("README.md has no Japanese part")
	}
	for lang, readme := range map[string]string{"en": en, "ja": ja} {
		t.Run(lang, func(t *testing.T) { testReadme(t, readme, readmeTexts[lang]) })
	}
}

func testReadme(t *testing.T, readme string, x readmeText) {
	h := newHarness(t)
	inReadme := func(line string) {
		t.Helper()
		if !strings.Contains(readme, line) {
			t.Fatalf("README.md has no line %q", line)
		}
	}
	// sh runs one README line (with stdin for a here-document).
	sh := func(line, stdin string) string {
		t.Helper()
		inReadme(line)
		args := shellWords(t, strings.TrimSuffix(line, " <<'EOF'"))
		if args[0] != "atask" {
			t.Fatalf("not an atask command: %q", line)
		}
		out, errOut, code := h.run(stdin, nil, args[1:]...)
		if code != 0 || errOut != "" {
			t.Fatalf("%s: exit %d\n%s", line, code, errOut)
		}
		return out
	}
	// shown checks that what a command printed is in the README, line by line.
	shown := func(out string) {
		t.Helper()
		for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			inReadme("# " + l + "\n")
		}
	}
	fill := func(upTo int) {
		t.Helper()
		for {
			id := strings.TrimSpace(h.mustRun("add", "filler", "-s", "done"))
			if id == fmt.Sprint(upTo) {
				return
			}
		}
	}

	// The six commands you will use
	if got := sh(`atask init`, ""); strings.TrimSpace(got) != h.workspace() {
		t.Fatalf("init printed %q", got)
	}
	fill(8)
	h.mustRun("add", x.ciTitle, "-a", "bob") // 9
	fill(11)
	if got := sh(x.add, ""); got != "12\n" {
		t.Fatalf("add printed %q", got)
	}
	inReadme(x.add + "   # => 12\n")
	wantLs := "atask-12   P1 " + x.addTitle + " +docs @alice\natask-9       " + x.ciTitle + " @bob\n"
	got := sh(`atask ls`, "")
	if got != wantLs {
		t.Fatalf("ls = %q, want %q", got, wantLs)
	}
	shown(got)
	if got := sh(`atask show 12`, ""); !strings.HasPrefix(got, "atask-12 [open] "+x.addTitle+"\n") {
		t.Fatalf("show = %q", got)
	}
	sh(`atask edit 12 -s waiting -a bob`, "")
	sh(x.comment, "")
	sh(x.done, "")
	show := h.mustRun("show", "12")
	for _, want := range []string{"atask-12 [done] ", "assignee: bob", shellWords(t, x.comment)[3], shellWords(t, x.done)[4]} {
		if !strings.Contains(show, want) {
			t.Errorf("show 12 lacks %q:\n%s", want, show)
		}
	}
	inReadme(x.cancel)

	// Talking between sessions
	inReadme(`export ATASK_THREAD=web__login`)
	h.env["ATASK_THREAD"] = "web__login"
	fill(29)
	sh(x.postStart, "")
	inReadme(strings.TrimSpace(x.questionBody))
	if got := sh(x.postQuestion, x.questionBody); got != "31\n" {
		t.Fatalf("post question printed %q", got)
	}
	inReadme("# => 31 ")
	sh(x.postRequest, "")
	sh(x.postDone, "")
	// the most recently updated first
	wantStuck := "atask-33      [review] " + x.startTitle + " +done (web__login)\n" +
		"atask-32      [waiting] " + x.request + " +request (web__login)\n" +
		"atask-31      [waiting] " + x.question + " +question (web__login)\n"
	stuck := sh(`atask ls -s waiting,review`, "")
	if stuck != wantStuck {
		t.Fatalf("ls -s waiting,review = %q, want %q", stuck, wantStuck)
	}
	shown(stuck)
	sh(x.answer, "")
	sh(`atask edit 31 -a carol`, "")
	talk := sh(`atask ls --thread web__login --all`, "")
	wantTalk := "atask-30      [done] " + x.startTitle + " +start\n" +
		"atask-31      [done] " + x.question + " +question @carol\n" +
		"atask-32      [waiting] " + x.request + " +request\n" +
		"atask-33      [review] " + x.startTitle + " +done\n"
	if talk != wantTalk {
		t.Fatalf("ls --thread = %q, want %q", talk, wantTalk)
	}
	shown(talk)
	sh(x.keepOpen, "")
	if got := h.mustRun("keep", "web__login"); got != x.keepReason+"\n" {
		t.Fatalf("keep = %q", got)
	}
	sh(`atask keep-open --off`, "")
	if got := h.mustRun("keep", "web__login"); got != "" {
		t.Fatalf("keep after --off = %q", got)
	}
}

// shellWords splits a command line at spaces, honouring "…" and '…'.
func shellWords(t *testing.T, line string) []string {
	t.Helper()
	var words []string
	var cur strings.Builder
	quote, inWord := rune(0), false
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		t.Fatalf("unbalanced quote in %q", line)
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// TestThreadRulesFromCwd: thread names come from the cwd via thread.rules.
func TestThreadRulesFromCwd(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[[thread.rules]]
pattern  = "^~/notes/(?:\\d{4}-\\d{2}-\\d{2}/)?(?P<task>[^/]+)"
template = "notes__{task}"
[[thread.rules]]
pattern  = "^~/src/(?P<repo>[^/]+)/(?P<task>[^/]+)"
template = "{repo}__{task}"
`)
	db := h.workspace()
	cases := []struct {
		dir, want string
	}{
		{"homedir/src/app/fix-login", "app__fix-login"},
		{"homedir/src/app/fix-login/internal/deep", "app__fix-login"},
		{"homedir/notes/2026-01-02/write-up", "notes__write-up"},
		{"homedir/notes/plain", "notes__plain"},
	}
	for _, c := range cases {
		h.cwd = h.mkdir(c.dir)
		out, errOut, code := h.run("", map[string]string{"ATASK_DB": db}, "post", "start", "hello")
		if code != 0 {
			t.Fatalf("%s: exit %d %s", c.dir, code, errOut)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(h.mustRun("--db", db, "show", strings.TrimSpace(out), "--format", "json")), &got); err != nil {
			t.Fatal(err)
		}
		if got["thread"] != c.want {
			t.Errorf("%s: got thread %v, want %s", c.dir, got["thread"], c.want)
		}
		// --mine is the same thread
		if mine := h.mustRun("--db", db, "ls", "--mine", "--all", "--format", "tsv"); !strings.Contains(mine, "\t"+c.want+"\t") {
			t.Errorf("%s: ls --mine = %q", c.dir, mine)
		}
	}
	// No rule matches: exit 1 with a hint.
	h.cwd = h.mkdir("elsewhere")
	if errOut := h.fails(1, map[string]string{"ATASK_DB": db}, "post", "start", "x"); !strings.Contains(errOut, "hint:") {
		t.Fatalf("stderr %q", errOut)
	}
}

// TestDoneTouchesOnlyOne: finishing one item leaves the other items of the
// same thread alone.
func TestDoneTouchesOnlyOne(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	for i := 0; i < 4; i++ {
		h.mustRun("post", "request", fmt.Sprintf("r%d", i), "--thread", "demo")
	}
	h.mustRun("done", "2")
	out := h.mustRun("ls", "--thread", "demo", "--all", "--format", "tsv")
	want := map[string]string{"1": "waiting", "2": "done", "3": "waiting", "4": "waiting"}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("ls = %q", out)
	}
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if want[f[0]] != f[1] {
			t.Errorf("item %s is %s, want %s", f[0], f[1], want[f[0]])
		}
	}
}

func TestConfigShowJSONWithoutFile(t *testing.T) {
	h := newHarness(t)
	h.env["XDG_DATA_HOME"] = filepath.Join(h.root, "xdg")
	var got map[string]any
	if err := json.Unmarshal([]byte(h.mustRun("config", "show", "--format", "json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["found_by"] != "xdg" || got["config_exists"] != false || got["role"] != "human" {
		t.Fatalf("config show = %v", got)
	}
	// With no workspace at all, commands still work in the XDG data dir.
	h.mustRun("post", "start", "hi", "--thread", "t")
	if _, err := os.Stat(filepath.Join(h.root, "xdg", "atask", "atask.db")); err != nil {
		t.Fatal(err)
	}
}

// TestConfigErrors: a config that cannot be used stops every command with exit 1.
func TestConfigErrors(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	for _, cfg := range []string{
		"[policy.roles.worker]\ndeny = [\"todo.ad\"]\n",
		"[policy.roles.worker]\ndeny = [\"finish\"]\n",
		"[post]\nquestion = { status = \"asking\" }\n",
		"[post]\nkeep = { status = \"open\" }\n",
		"not toml",
	} {
		h.writeConfig(cfg)
		if errOut := h.fails(1, nil, "ls"); !strings.Contains(errOut, "config:") {
			t.Errorf("%q: stderr %q", cfg, errOut)
		}
	}
}
