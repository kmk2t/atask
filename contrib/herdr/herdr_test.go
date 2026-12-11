// Package herdr_test checks that the functions in atask-herdr.sh answer like
// the Markdown-reading functions they replace: a few threads (scenes) are
// written into a new database with atask post / done / keep-open
// (config.example.toml), and testdata/run-queries.sh is run against it.
// testdata/expected.txt holds what the Markdown versions printed for the same
// threads kept as one file each; it has not changed since atask 0.x, so the
// four queries still give the answers they gave then.
package herdr_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/cli"
)

// TestCoreDoesNotNameHerdr: the core (cmd/, internal/) knows nothing about
// herdr; everything specific to it lives in this directory. (The check lives
// here so that the core's own files need not spell the name either.)
func TestCoreDoesNotNameHerdr(t *testing.T) {
	for _, dir := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if bytes.Contains(bytes.ToLower(data), []byte("herdr")) {
				t.Errorf("%s names herdr", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// workspace is a new .atask/ with the given config, driven in-process.
type workspace struct {
	t    *testing.T
	root string
	home string
	dir  string // <root>/.atask
	app  *cli.App
}

func newWorkspace(t *testing.T, configFile string) *workspace {
	t.Helper()
	root := t.TempDir()
	clock := time.Date(2026, 11, 28, 22, 0, 0, 0, time.FixedZone("", 9*3600))
	w := &workspace{t: t, root: root, home: filepath.Join(root, "home"), dir: filepath.Join(root, ".atask")}
	w.app = &cli.App{
		Now:   func() time.Time { clock = clock.Add(time.Minute); return clock },
		Getwd: func() (string, error) { return root, nil },
	}
	w.run(nil, "init", root)
	cfg, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "config.toml"), cfg, 0o644); err != nil {
		t.Fatal(err)
	}
	return w
}

// exec runs one command and returns stdout, stderr and the exit code.
func (w *workspace) exec(env map[string]string, args ...string) (string, string, int) {
	all := map[string]string{"HOME": w.home}
	for k, v := range env {
		all[k] = v
	}
	var out, errOut bytes.Buffer
	code := w.app.Run(args, all, strings.NewReader(""), &out, &errOut)
	return out.String(), errOut.String(), code
}

// run is exec for a command that must succeed.
func (w *workspace) run(env map[string]string, args ...string) string {
	w.t.Helper()
	out, errOut, code := w.exec(env, args...)
	if code != 0 {
		w.t.Fatalf("atask %s: exit %d\n%s", strings.Join(args, " "), code, errOut)
	}
	return out
}

// A scene is what the sessions of one thread wrote, in order.
type scene struct {
	thread string
	steps  []sceneStep
}

// sceneStep is one write: a post (answered or not), or a keep-open mark.
type sceneStep struct {
	post, title string // atask post <post> <title>
	answered    bool   // the manager then answered it: atask done <number>
	keep        string // atask keep-open <keep>
	keepOff     bool   // atask keep-open --off
}

func post(name, title string) sceneStep { return sceneStep{post: name, title: title} }
func answered(name, title string) sceneStep {
	return sceneStep{post: name, title: title, answered: true}
}
func keep(reason string) sceneStep { return sceneStep{keep: reason} }

var keepOff = sceneStep{keepOff: true}

// scenes are the threads testdata/expected.txt answers for (as <thread>.md).
var scenes = []scene{
	// waits for an answer: the newest item is a request nobody answered
	{"a__waiting-request", []sceneStep{
		post("start", "作業の開始"),
		post("decision", "名前の仮決め（OK なら受け入れ）"),
		post("request", "PR 作成"),
	}},
	// reported as done and not checked yet; a dev server keeps the session open
	{"b__done-keep-open", []sceneStep{
		post("start", "作業の開始"),
		answered("request", "PR 作成"),
		answered("request", "マージ #12"),
		post("done", "作業の完了"),
		keep("開発サーバーを動かしている"),
	}},
	// everything answered, and keep-open taken back
	{"c__keep-open-off", []sceneStep{
		post("start", "作業の開始"),
		keep("確認のため開けておく"),
		answered("blocker", "push できない"),
		answered("question", "名前はどちらにするか"),
		answered("done", "作業の完了"),
		keepOff,
	}},
	// an open question, but the newest item is not one that waits
	{"d__question-not-last", []sceneStep{
		post("question", "どちらの名前にするか"),
		post("decision", "返事を待つ間は a で進める"),
	}},
	// nothing waits; keep-open --off without a mark changes nothing
	{"e__keep-open-none", []sceneStep{
		post("start", "作業の開始"),
		keepOff,
		answered("decision", "仮決め"),
	}},
}

// write performs the scenes with atask commands, as the sessions and the
// manager would. It returns the number of the first unanswered request.
func (w *workspace) write(scenes []scene) (request string) {
	w.t.Helper()
	for _, sc := range scenes {
		for _, s := range sc.steps {
			switch {
			case s.keepOff:
				w.run(nil, "keep-open", "--off", "--thread", sc.thread)
			case s.keep != "":
				w.run(nil, "keep-open", s.keep, "--thread", sc.thread)
			default:
				id := strings.TrimSpace(w.run(nil, "post", s.post, s.title, "--thread", sc.thread))
				if s.answered {
					w.run(nil, "done", id)
				} else if s.post == "request" && request == "" {
					request = id
				}
			}
		}
	}
	return request
}

// bash runs a script that has sourced atask-herdr.sh, against the workspace.
func (w *workspace) bash(bash, bin, script string) string {
	w.t.Helper()
	cmd := exec.Command(bash, "-c", ". ./atask-herdr.sh && "+script)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + w.home, "ATASK_BIN=" + bin, "ATASK_DB=" + w.dir, "LC_ALL=C"}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		w.t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	if stderr.Len() > 0 {
		w.t.Errorf("stderr:\n%s", stderr.String())
	}
	return string(got)
}

func TestFunctionsMatchMarkdownVersions(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	w := newWorkspace(t, "config.example.toml")
	bin := filepath.Join(w.root, "atask")
	build := exec.Command("go", "build", "-o", bin, "github.com/kmk2t/atask/cmd/atask")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	request := w.write(scenes)

	// The four queries, run by bash against that database.
	got := w.bash(bash, bin, `. testdata/run-queries.sh`)
	want, err := os.ReadFile(filepath.Join("testdata", "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("atask-herdr.sh differs from testdata/expected.txt\n--- got\n%s--- want\n%s", got, want)
	}

	// atask_last_ask: one line for a thread that waits, nothing for the others.
	got = w.bash(bash, bin, `for f in a__waiting-request.md b__done-keep-open.md c__keep-open-off.md d__question-not-last.md zz__missing.md ""; do atask_last_ask "$f"; done`)
	lines := regexp.MustCompile(`^\[request\] 2026-11-28 \d\d:\d\d PR 作成 \(atask-` + request + `\)\n\[done\] 2026-11-28 \d\d:\d\d 作業の完了 \(atask-\d+\)\n$`)
	if !lines.MatchString(got) {
		t.Errorf("atask_last_ask printed\n%s", got)
	}
}

// TestExampleConfigRoles: with config.example.toml a worker writes reports,
// comments and keep-open; a designer may also add items; neither may change
// or close them.
func TestExampleConfigRoles(t *testing.T) {
	w := newWorkspace(t, "config.example.toml")
	as := func(role string) map[string]string {
		return map[string]string{"ATASK_ROLE": role, "ATASK_THREAD": "app__fix-login"}
	}
	id := strings.TrimSpace(w.run(as("worker"), "post", "question", "which name?"))
	if got := w.run(nil, "ls", "-a", "manager"); !strings.Contains(got, "[waiting] which name? +question @manager (app__fix-login)") {
		t.Fatalf("ls -a manager = %q", got)
	}
	w.run(as("worker"), "comment", id, "a or b")
	w.run(as("worker"), "keep-open", "dev server")
	w.run(as("designer"), "add", "T1 store", "-l", "simplify")
	for _, c := range [][]string{
		{"worker", "add", "x"}, {"worker", "edit", id, "-p", "1"}, {"worker", "done", id}, {"worker", "cancel", id, "-m", "x"},
		{"worker", "reopen", id}, {"designer", "edit", id, "-p", "1"}, {"designer", "done", id},
	} {
		if _, errOut, code := w.exec(as(c[0]), c[1:]...); code != 4 {
			t.Errorf("%s: exit %d, want 4\n%s", strings.Join(c, " "), code, errOut)
		}
	}
	w.run(as("manager"), "done", id, "-m", "a")
	if got := w.run(nil, "awaiting", "app__fix-login"); got != "" {
		t.Errorf("awaiting = %q", got)
	}
}

// TestOldConfigStillWorks: a config written for atask 0.x (testdata/config-0.x.toml,
// the one this setup used) is read as it is. A worker can post, comment and
// keep-open; closing and changing items is refused with exit code 4.
func TestOldConfigStillWorks(t *testing.T) {
	w := newWorkspace(t, filepath.Join("testdata", "config-0.x.toml"))
	var shown struct {
		Role   string `json:"role"`
		Config struct {
			Identity struct {
				RoleEnv string `json:"role_env"`
			} `json:"identity"`
			Thread struct {
				Env string `json:"env"`
			} `json:"thread"`
			Post []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"post"`
		} `json:"config"`
	}
	if err := json.Unmarshal([]byte(w.run(nil, "config", "show", "--format", "json")), &shown); err != nil {
		t.Fatal(err)
	}
	var presets []string
	for _, p := range shown.Config.Post {
		presets = append(presets, p.Name+"="+p.Status)
	}
	if got, want := strings.Join(presets, " "), "start=done decision=done question=waiting request=waiting blocker=waiting done=review answer=done approval=done wait=done"; got != want {
		t.Fatalf("presets = %q, want %q", got, want)
	}
	if shown.Role != "manager" {
		t.Fatalf("default role = %q", shown.Role)
	}
	as := func(role string) map[string]string {
		return map[string]string{shown.Config.Identity.RoleEnv: role, shown.Config.Thread.Env: "app__fix-login"}
	}

	id := strings.TrimSpace(w.run(as("worker"), "post", "request", "PR 作成", "--body-file", "/dev/null"))
	w.run(as("worker"), "post", "start", "着手")
	w.run(as("worker"), "comment", id, "補足")
	w.run(as("worker"), "keep-open", "dev サーバー")
	doneID := strings.TrimSpace(w.run(as("designer"), "post", "done", "設計の完了"))
	for _, c := range [][]string{
		{"worker", "done", id}, {"worker", "resolve", id, "--note", "x"}, {"worker", "close", id}, {"worker", "add", "x"},
		{"worker", "edit", id, "-a", "x"}, {"worker", "cancel", id, "-m", "x"}, {"worker", "reopen", id},
		{"designer", "done", id}, {"designer", "edit", id, "-a", "x"},
	} {
		_, errOut, code := w.exec(as(c[0]), c[1:]...)
		if code != 4 || !strings.Contains(errOut, "[request]") {
			t.Errorf("%s: exit %d, want 4 with the config's ask text\n%s", strings.Join(c, " "), code, errOut)
		}
	}
	if got := w.run(nil, "awaiting", "app__fix-login", "--format", "tsv"); got != "done\t"+doneID+"\n" {
		t.Errorf("awaiting = %q", got)
	}
	if got := w.run(nil, "counts"); got != "app__fix-login\t2\n" {
		t.Errorf("counts = %q", got)
	}
	// The manager (the default role) answers the way it did in 0.x.
	w.run(nil, "resolve", id, "--note", "承認: PR 作成", "--if", "open")
	w.run(nil, "close", doneID, "--note", "確認した")
	if got := w.run(nil, "open-count", "app__fix-login"); got != "0\n" {
		t.Errorf("open-count = %q", got)
	}
	if got := w.run(nil, "keep", "app__fix-login"); got != "dev サーバー\n" {
		t.Errorf("keep = %q", got)
	}
	if got := w.run(nil, "show", id); !strings.Contains(got, "承認: PR 作成") || !strings.Contains(got, "-- manager, ") {
		t.Errorf("show = %q", got)
	}
}
