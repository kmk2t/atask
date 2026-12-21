package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func TestThreadsAPI(t *testing.T) {
	srv := boardServer(t, boardConfig, []item.AddInput{
		{Title: "old start", Labels: []string{"start"}, Thread: "old"},
		{Title: "ask the human", Status: "waiting", Assignee: "user", Labels: []string{"question"}, Thread: "person"},
		{Title: "the work", Assignee: "lead", Thread: "agent"},
		{Title: "check it", Status: "review", Assignee: "lead", Labels: []string{"done"}, Thread: "agent"},
		{Title: "in hand", Assignee: "lead", Thread: "busy"},
		{Title: "no thread", Assignee: "lead"},
		{Title: "finished today", Status: "done", Thread: "recent"},
	})
	f := &fixture{t: t, srv: srv}
	recent, err := srv.opt.Store.List(context.Background(), store.Filter{Grep: "finished today"})
	if err != nil || len(recent) != 1 {
		t.Fatal(recent, err)
	}
	since := recent[0].UpdatedAt

	type summary struct {
		Thread   string           `json:"thread"`
		State    string           `json:"state"`
		Turn     string           `json:"turn"`
		Person   bool             `json:"person"`
		Awaiting *item.BoardItem  `json:"awaiting"`
		Work     *item.BoardItem  `json:"work"`
		Posts    []map[string]any `json:"posts"`
	}
	list := func(path string) []summary {
		t.Helper()
		w := f.get(path)
		wantCode(t, w, http.StatusOK)
		return decodeJSON[struct {
			Threads []summary `json:"threads"`
		}](t, w).Threads
	}
	names := func(l []summary) string {
		var out []string
		for _, s := range l {
			out = append(out, s.Thread+":"+s.State)
		}
		return strings.Join(out, " ")
	}
	if got, want := names(list("/api/threads")), "person:waiting agent:waiting busy:working"; got != want {
		t.Errorf("threads = %q, want %q", got, want)
	}
	got := list("/api/threads?since=" + url.QueryEscape(since))
	if n, want := names(got), "person:waiting agent:waiting busy:working recent:closed"; n != want {
		t.Errorf("threads since %s = %q, want %q", since, n, want)
	}
	p := got[0]
	if p.Turn != "user" || !p.Person || p.Awaiting == nil || p.Awaiting.Title != "ask the human" ||
		len(p.Posts) != 1 || p.Posts[0]["kind"] != "question" {
		t.Errorf("person thread = %+v", p)
	}
	if a := got[1]; a.Turn != "lead" || a.Person || a.Work == nil || a.Work.Title != "the work" || a.Awaiting.Title != "check it" {
		t.Errorf("agent thread = %+v", a)
	}
	if b := got[2]; b.Turn != "lead" || b.Awaiting != nil || b.Work.Title != "in hand" {
		t.Errorf("busy thread = %+v", b)
	}
	wantCode(t, f.get("/api/threads?since=x"), http.StatusBadRequest)
}
