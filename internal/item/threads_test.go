package item

import (
	"fmt"
	"testing"

	"github.com/kmk2t/atask/internal/store"
)

const threadsConfig = `
[assignees.names]
user = { kind = "person", desc = "the human" }
lead = { desc = "the coordinator" }
`

func threadItem(n int64, status, assignee string, labels ...string) store.Item {
	at := fmt.Sprintf("2026-12-21T10:%02d:00+09:00", n)
	if labels == nil {
		labels = []string{}
	}
	return store.Item{ID: n, Status: status, Title: fmt.Sprintf("item %d", n), Assignee: assignee, Labels: labels,
		Thread: "web__login", CreatedAt: at, UpdatedAt: at}
}

func TestSummarizeThread(t *testing.T) {
	cfg := parse(t, threadsConfig)
	for _, tc := range []struct {
		name           string
		items          []store.Item
		state, turn    string
		person         bool
		awaiting, work int64
		since          string
	}{
		{name: "a person's question",
			items: []store.Item{threadItem(1, "open", "lead"), threadItem(2, "done", "", "start"), threadItem(3, "waiting", "user", "question")},
			state: ThreadWaiting, turn: "user", person: true, awaiting: 3, work: 1, since: "2026-12-21T10:03:00+09:00"},
		{name: "done for an agent to check",
			items: []store.Item{threadItem(1, "open", "lead"), threadItem(2, "review", "lead", "done")},
			state: ThreadWaiting, turn: "lead", awaiting: 2, work: 1, since: "2026-12-21T10:02:00+09:00"},
		{name: "keep-open is not what the thread waits on",
			items: []store.Item{threadItem(1, "open", "lead"), threadItem(2, "waiting", "user", "question"), threadItem(3, "open", "", "keep")},
			state: ThreadWaiting, turn: "user", person: true, awaiting: 2, work: 1, since: "2026-12-21T10:02:00+09:00"},
		{name: "work in hand",
			items: []store.Item{threadItem(1, "open", "lead"), threadItem(2, "done", "", "start"), threadItem(3, "done", "", "decision")},
			state: ThreadWorking, turn: "lead", work: 1, since: "2026-12-21T10:03:00+09:00"},
		{name: "only posts are open",
			items: []store.Item{threadItem(1, "done", "lead"), threadItem(2, "open", "lead", "start")},
			state: ThreadClosed, work: 1, since: "2026-12-21T10:02:00+09:00"},
	} {
		s := SummarizeThread(cfg, "web__login", tc.items)
		if s.State != tc.state || s.Turn != tc.turn || s.Person != tc.person || s.Since != tc.since {
			t.Errorf("%s: state %q turn %q person %v since %q, want %q %q %v %q", tc.name, s.State, s.Turn, s.Person, s.Since,
				tc.state, tc.turn, tc.person, tc.since)
		}
		if (s.Awaiting == nil) != (tc.awaiting == 0) || (s.Awaiting != nil && s.Awaiting.ID != tc.awaiting) {
			t.Errorf("%s: awaiting %+v, want %d", tc.name, s.Awaiting, tc.awaiting)
		}
		if s.Work == nil || s.Work.ID != tc.work {
			t.Errorf("%s: work %+v, want %d", tc.name, s.Work, tc.work)
		}
		if s.UpdatedAt != tc.items[len(tc.items)-1].UpdatedAt || s.Thread != "web__login" {
			t.Errorf("%s: %+v", tc.name, s)
		}
	}
}

func TestSummarizeThreadPosts(t *testing.T) {
	cfg := parse(t, threadsConfig)
	items := []store.Item{threadItem(1, "open", "lead")}
	for n := int64(2); n <= 15; n++ {
		kind := "decision"
		if n%2 == 0 {
			kind = "start"
		}
		items = append(items, threadItem(n, "done", "", kind, "web"))
	}
	items[3], items[9] = items[9], items[3]
	s := SummarizeThread(cfg, "web__login", items)
	if len(s.Posts) != MaxThreadPosts {
		t.Fatalf("%d posts, want %d: %+v", len(s.Posts), MaxThreadPosts, s.Posts)
	}
	for i, p := range s.Posts {
		id := int64(4 + i)
		want := "decision"
		if id%2 == 0 {
			want = "start"
		}
		if p.ID != id || p.Kind != want || p.Status != "done" {
			t.Errorf("post %d = %+v, want atask-%d %s", i, p, id, want)
		}
	}
	if s.Work == nil || s.Work.ID != 1 || s.State != ThreadWorking {
		t.Errorf("%+v", s)
	}
}

func TestSummarizeThreadWithoutWork(t *testing.T) {
	cfg := parse(t, threadsConfig)
	s := SummarizeThread(cfg, "x", []store.Item{threadItem(1, "done", "", "start")})
	if s.Work != nil || s.State != ThreadClosed || len(s.Posts) != 1 {
		t.Errorf("%+v", s)
	}
}
