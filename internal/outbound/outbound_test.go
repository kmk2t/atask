package outbound

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/config"
)

// The cases follow plugins/tests/test_outbound.sh (the plugin's guard), with
// the same [outbound] words and patterns, so that both find the same things.
// The one difference is #N: the guard lets through a number that exists in
// the target repository and anything below four digits; here every #N is
// found, since a report has no target repository.
func rules(t *testing.T, threads ...string) Rules {
	t.Helper()
	cfg := config.Default()
	err := config.Parse(`
[outbound]
words = ["_memo/", "localmux", "管理セッション"]
patterns = ["kaizen *#?[0-9]+"]
`, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, threads...)
}

func TestFind(t *testing.T) {
	r := rules(t, "configs__fix-log", "web")
	cases := []struct {
		text string
		want []Hit
	}{
		// item numbers
		{"follows atask-1234", []Hit{{KindItem, "atask-1234"}}},
		{"atask #1234 の件", []Hit{{KindItem, "atask #1234"}}},
		{"atask の 1234 の続き", []Hit{{KindItem, "atask の 1234"}}},
		{"ATASK-12 and atask item 7", []Hit{{KindItem, "ATASK-12"}, {KindItem, "atask item 7"}}},
		{"Fix more (atask-77)", []Hit{{KindItem, "atask-77"}}},
		{"fix/atask-88", []Hit{{KindItem, "atask-88"}}},
		{"atask 0.5.1 changed the output", nil},
		{"atask-agent and atask12x", nil},
		{"myatask-3", nil},
		{"written for atask 0.x and atask 1.2.3; backups are atask-20260102.db", nil},
		// a GitHub reference to a repository named atask is not an item number,
		// but here every #N is refused (write it as a URL)
		{"follows me/atask#18", []Hit{{KindRef, "me/atask#18"}}},
		{"PR をマージ（atask-3 の続き）", []Hit{{KindItem, "atask-3"}}},
		{"「#19」と（example/web#4）", []Hit{{KindRef, "example/web#4"}, {KindRef, "#19"}}},
		// #N: every number (the guard checks four or five digits against the repository)
		{"see #12", []Hit{{KindRef, "#12"}}},
		{"#1234 の続き", []Hit{{KindRef, "#1234"}}},
		{"like cli/cli#7000", []Hit{{KindRef, "cli/cli#7000"}}},
		{"＃3 も", []Hit{{KindRef, "＃3"}}},
		{"atask #9 は番号だけ", []Hit{{KindItem, "atask #9"}}},
		{"PR: https://github.com/me/repo/pull/19", nil},
		{"https://github.com/me/repo/pull/19#issuecomment-1 and f.go#L12", nil},
		{"## 1. Heading", nil},
		{"&#123; and a/b/#4 and x#5", nil},
		// thread names: composite names only
		{"from configs__fix-log", []Hit{{KindThread, "configs__fix-log"}}},
		{"the web page", nil},
		// report labels
		{"[start] noted, [done] too", []Hit{{KindLabel, "[start]"}, {KindLabel, "[done]"}}},
		{"start and done", nil},
		// [outbound] words (ignoring ASCII case) and patterns
		{"see LocalMux", []Hit{{KindWord, "localmux"}}},
		{"notes in _memo/plan.md", []Hit{{KindWord, "_memo/"}}},
		{"管理セッションで確かめた", []Hit{{KindWord, "管理セッション"}}},
		{"done in kaizen #12", []Hit{{KindRef, "#12"}, {KindWord, "kaizen #12"}}},
		// several lines
		{"Added the form.\n- PR: https://github.com/me/repo/pull/3\n\nFound: 30 days", nil},
		{"one atask-1\ntwo atask-1\nthree #4", []Hit{{KindItem, "atask-1"}, {KindRef, "#4"}}},
	}
	for _, c := range cases {
		if got := r.Find(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Find(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestDescribe(t *testing.T) {
	r := rules(t, "web__login")
	got := Describe(r.Find("[done] web__login localmux #3 atask-2 #4"))
	want := strings.Join([]string{
		`- atask item number: "atask-2" -> remove it and say what the work is in plain words`,
		`- #number: "#3", "#4" -> write a GitHub issue or pull request as its URL (https://github.com/<owner>/<repo>/pull/<n>); remove atask item numbers`,
		`- atask thread name: "web__login" -> remove it`,
		`- atask report label: "[done]" -> say it in plain words (what was decided, what is done)`,
		`- local word from [outbound] in the atask config: "localmux" -> remove it, or use a general word (a relative path inside the repository for a path)`,
	}, "\n")
	if got != want {
		t.Errorf("Describe =\n%s\nwant\n%s", got, want)
	}
}

// The words of the always-words file are made up.
func alwaysRules(t *testing.T, file string) Rules {
	t.Helper()
	cfg := config.Default()
	if err := config.Parse("[outbound]\nalways_words_file = \""+file+"\"\n", &cfg); err != nil {
		t.Fatal(err)
	}
	return New(cfg)
}

func writeAlways(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "always.txt")
	body := "# made-up names\nZorblax Quint\n\n  架空太郎  \nｍｉｘｅｄ\r\n"
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAlways(t *testing.T) {
	r := alwaysRules(t, writeAlways(t))
	cases := []struct {
		text string
		want []Hit
	}{
		{"reviewed by Zorblax Quint", []Hit{{KindAlways, "line 2"}}},
		{"reviewed by zorblax quint", []Hit{{KindAlways, "line 2"}}},
		{"reviewed by ＺＯＲＢＬＡＸ　Quint", nil}, // an ideographic space is not a space
		{"reviewed by ＺＯＲＢＬＡＸ Ｑｕｉｎｔ", []Hit{{KindAlways, "line 2"}}},
		{"架空太郎さんと確かめた", []Hit{{KindAlways, "line 4"}}},
		{"a MIXED case", []Hit{{KindAlways, "line 5"}}},
		{"# made-up names, Zorblax only", nil},
		{"nothing here", nil},
		{"架空太郎\nZorblax Quint, 架空太郎", []Hit{{KindAlways, "line 4"}, {KindAlways, "line 2"}}},
	}
	for _, c := range cases {
		if got := r.Find(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Find(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	got := Describe(r.Find("Zorblax Quint, 架空太郎"))
	want := "- word from the file of [outbound] always_words_file (the word itself is not shown): line 2, line 4 -> remove it or say it in general terms (a role instead of a name)"
	if got != want {
		t.Errorf("Describe =\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(got, "Zorblax") || strings.Contains(got, "架空") {
		t.Errorf("Describe shows the word: %s", got)
	}
}

func TestAlwaysNoFile(t *testing.T) {
	r := alwaysRules(t, filepath.Join(t.TempDir(), "missing.txt"))
	if got := r.Find("Zorblax Quint"); got != nil {
		t.Errorf("Find = %v, want nothing", got)
	}
}

func TestAlwaysHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, "always.txt"), []byte("Zorblax\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := alwaysRules(t, "~/always.txt")
	if got := r.Find("by zorblax"); !reflect.DeepEqual(got, []Hit{{KindAlways, "line 1"}}) {
		t.Errorf("Find = %v", got)
	}
}

func TestNoOutboundSection(t *testing.T) {
	r := New(config.Default())
	got := r.Find("atask-1 #2 [question] localmux")
	want := []Hit{{KindItem, "atask-1"}, {KindRef, "#2"}, {KindLabel, "[question]"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Find = %v, want %v", got, want)
	}
}
