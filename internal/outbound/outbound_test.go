package outbound

import (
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

func TestNoOutboundSection(t *testing.T) {
	r := New(config.Default())
	got := r.Find("atask-1 #2 [question] localmux")
	want := []Hit{{KindItem, "atask-1"}, {KindRef, "#2"}, {KindLabel, "[question]"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Find = %v, want %v", got, want)
	}
}
