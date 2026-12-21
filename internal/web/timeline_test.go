package web

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func TestThreadAPI(t *testing.T) {
	srv := boardServer(t, boardConfig, []item.AddInput{
		{Title: "the work", Assignee: "lead", Thread: "t"},
		{Title: "ask the human", Status: "waiting", Assignee: "user", Labels: []string{"question"}, Thread: "t", Body: "which one?"},
		{Title: "elsewhere", Thread: "other"},
	})
	ctx := context.Background()
	if _, err := srv.opt.Items().Comment(ctx, 1, "started"); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.opt.Items().Done(ctx, 2, item.CloseInput{Note: "the first one"}); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, srv: srv}
	w := f.get("/api/thread?name=t")
	wantCode(t, w, http.StatusOK)
	tl := decodeJSON[item.Timeline](t, w)
	if tl.Summary.Thread != "t" || tl.Summary.State != item.ThreadWorking || tl.Summary.Work == nil || tl.Summary.Work.ID != 1 {
		t.Errorf("summary = %+v", tl.Summary)
	}
	var got []string
	for _, r := range tl.Rows {
		got = append(got, r.Type)
	}
	if strings.Join(got, " ") != "item item comment comment" {
		t.Fatalf("rows = %v", got)
	}
	if r := tl.Rows[1]; r.Item == nil || r.Item.Title != "ask the human" || r.Kind != "question" || r.Body != "which one?" {
		t.Errorf("question row = %+v", r)
	}
	if r := tl.Rows[2]; r.ItemID != 1 || r.Author != "lead" || r.Body != "started" || r.Closes {
		t.Errorf("comment row = %+v", r)
	}
	if r := tl.Rows[3]; r.ItemID != 2 || r.Body != "the first one" || !r.Closes {
		t.Errorf("closing note row = %+v", r)
	}
	wantCode(t, f.get("/api/thread?name=nope"), http.StatusNotFound)
	wantCode(t, f.get("/api/thread"), http.StatusBadRequest)
	wantCode(t, f.get("/api/thread?name="), http.StatusBadRequest)
}

// activityServer is a server whose clock the test sets.
func activityServer(t *testing.T) (*Server, *time.Time) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	if err := config.Parse(boardConfig, &cfg); err != nil {
		t.Fatal(err)
	}
	clock := new(time.Time)
	svc := func() *item.Service {
		return &item.Service{Store: st, Config: cfg, Actor: "lead", Now: func() time.Time { return *clock }}
	}
	srv, err := New(ctx, Options{Store: st, Items: svc, Actor: "lead", Hosts: []string{host}, Token: token, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	return srv, clock
}

func TestActivityAPI(t *testing.T) {
	srv, clock := activityServer(t)
	ctx := context.Background()
	svc := srv.opt.Items
	zone := time.FixedZone("", 9*3600)
	set := func(day, hour, min int) { *clock = time.Date(2026, 12, day, hour, min, 0, 0, zone) }
	add := func(in item.AddInput) int64 {
		t.Helper()
		id, err := svc().Add(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	set(8, 10, 0)
	old := add(item.AddInput{Title: "old", Assignee: "lead"})
	set(10, 9, 0)
	asked := add(item.AddInput{Title: "ask", Status: "waiting", Assignee: "user", Labels: []string{"question"}})
	set(10, 9, 10)
	if _, err := svc().Comment(ctx, old, "a note on the old one"); err != nil {
		t.Fatal(err)
	}
	set(10, 9, 20)
	if _, err := svc().Done(ctx, asked, item.CloseInput{Note: "answered"}); err != nil {
		t.Fatal(err)
	}
	set(10, 9, 30)
	task := add(item.AddInput{Title: "task", Assignee: "lead"})
	set(10, 9, 40)
	if _, err := svc().Done(ctx, task, item.CloseInput{}); err != nil {
		t.Fatal(err)
	}

	f := &fixture{t: t, srv: srv}
	get := func(path string) item.Activity {
		t.Helper()
		w := f.get(path)
		wantCode(t, w, http.StatusOK)
		return decodeJSON[item.Activity](t, w)
	}
	events := func(a item.Activity) string {
		var out []string
		for _, e := range a.Events {
			s := e.Type + ":" + e.Item.Title
			if e.Closes {
				s += "(closes)"
			}
			out = append(out, s)
		}
		return strings.Join(out, " ")
	}
	a := get("/api/activity?day=2026-12-10")
	if got, want := events(a), "closed:task new:task comment:ask(closes) comment:old new:ask"; got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
	if a.Day != "2026-12-10" || a.Total != 5 || a.Prev != "2026-12-08" {
		t.Errorf("day %q total %d prev %q", a.Day, a.Total, a.Prev)
	}
	if e := a.Events[3]; e.Author != "lead" || e.Body != "a note on the old one" || e.Kind != "" {
		t.Errorf("comment = %+v", e)
	}
	if e := a.Events[4]; e.Kind != "question" {
		t.Errorf("new question = %+v", e)
	}
	a = get("/api/activity?day=2026-12-10&limit=2")
	if got := events(a); got != "closed:task new:task" || a.Total != 5 {
		t.Errorf("limit=2: %q, total %d", got, a.Total)
	}
	a = get("/api/activity?day=2026-12-08")
	if events(a) != "new:old" || a.Prev != "" {
		t.Errorf("2026-12-08: %q prev %q", events(a), a.Prev)
	}
	if a = get("/api/activity?day=2026-12-09"); len(a.Events) != 0 || a.Prev != "2026-12-08" {
		t.Errorf("2026-12-09: %+v", a)
	}
	for _, q := range []string{"", "?day=", "?day=12/10", "?day=2026-12-10T09:00", "?day=2026-12-10&limit=0",
		"?day=2026-12-10&limit=2001", "?day=2026-12-10&limit=x"} {
		wantCode(t, f.get("/api/activity"+q), http.StatusBadRequest)
	}
}
