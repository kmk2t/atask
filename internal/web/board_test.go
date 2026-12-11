package web

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func TestBoard(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	if err := config.Parse(`
[status.backlog]
kind = "parked"
desc = "not now"

[assignees]
people = ["alice"]
`, &cfg); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 10, 9, 0, 0, 0, time.FixedZone("", 9*3600))
	svc := func() *item.Service {
		return &item.Service{Store: st, Config: cfg, Actor: "lead",
			Now: func() time.Time { clock = clock.Add(time.Minute); return clock }}
	}
	for _, in := range []item.AddInput{
		{Title: "try on the phone", Assignee: "alice"},
		{Title: "which name?", Status: "waiting", Assignee: "alice"},
		{Title: "may I merge?", Status: "waiting", Assignee: "lead"},
		{Title: "write it", Assignee: "worker", Labels: []string{"x"}},
		{Title: "nobody took it"},
		{Title: "someday", Status: "backlog", Assignee: "lead"},
		{Title: "finished", Status: "done", Assignee: "alice"},
		{Title: "a check nobody owns", Status: "review", Labels: []string{"x"}},
	} {
		if _, err := svc().Add(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := New(ctx, Options{Store: st, Items: svc, Actor: "lead", Hosts: []string{host}, Token: token, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	f := &fixture{t: t, st: st, srv: srv}

	type board struct {
		Sections []struct {
			Key    string `json:"key"`
			Count  int    `json:"count"`
			Groups []struct {
				Assignee string `json:"assignee"`
				Person   bool   `json:"person"`
				Items    []struct {
					ID int64 `json:"id"`
				} `json:"items"`
			} `json:"groups"`
		} `json:"sections"`
		Unassigned []struct {
			ID int64 `json:"id"`
		} `json:"unassigned"`
		Parked []item.StatusCount `json:"parked"`
		People []string           `json:"people"`
	}
	w := f.get("/api/board")
	wantCode(t, w, http.StatusOK)
	b := decodeJSON[board](t, w)
	type got struct {
		key, who string
		person   bool
		ids      []int
	}
	var flat []got
	for _, s := range b.Sections {
		for _, g := range s.Groups {
			ids := []int{}
			for _, it := range g.Items {
				ids = append(ids, int(it.ID))
			}
			flat = append(flat, got{s.Key, g.Assignee, g.Person, ids})
		}
	}
	want := []got{
		{"people", "alice", true, []int{2, 1}},
		{"answers", "lead", false, []int{3}},
		{"answers", "", false, []int{8}},
		{"progress", "worker", false, []int{4}},
	}
	if len(flat) != len(want) {
		t.Fatalf("groups = %+v", flat)
	}
	for i := range want {
		if flat[i].key != want[i].key || flat[i].who != want[i].who || flat[i].person != want[i].person || !equal(flat[i].ids, want[i].ids) {
			t.Fatalf("group %d = %+v, want %+v", i, flat[i], want[i])
		}
	}
	if len(b.Unassigned) != 1 || b.Unassigned[0].ID != 5 || len(b.Parked) != 1 || b.Parked[0] != (item.StatusCount{Status: "backlog", Count: 1}) ||
		len(b.People) != 1 || b.People[0] != "alice" {
		t.Fatalf("unassigned %+v parked %+v people %+v", b.Unassigned, b.Parked, b.People)
	}

	b = decodeJSON[board](t, f.get("/api/board?label=x"))
	if b.Sections[0].Count != 0 || b.Sections[1].Count != 1 || b.Sections[2].Count != 1 || len(b.Unassigned) != 0 {
		t.Fatalf("label=x: %+v", b)
	}

	meta := decodeJSON[map[string]any](t, f.get("/api/meta"))
	if p, _ := meta["people"].([]any); len(p) != 1 || p[0] != "alice" {
		t.Fatalf("meta people = %v", meta["people"])
	}
}
