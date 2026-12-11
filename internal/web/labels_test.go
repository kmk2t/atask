package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func newLabelsServer(t *testing.T, actor string) (*Server, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	if err := config.Parse(`
[labels]
how_to_add = "ask the lead"
[labels.names]
kaizen = { desc = "a note on the way of working", by = "lead" }
[[labels.groups]]
name = "repo"
desc = "the repository"
by = "lead"
register = ["lead"]
[labels.deny]
backlog = "use the status backlog"
`, &cfg); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 12, 10, 9, 0, 0, 0, time.Local) }
	svc := func() *item.Service { return &item.Service{Store: st, Config: cfg, Actor: actor, Now: now} }
	lead := &item.Service{Store: st, Config: config.Default(), Actor: "lead", Now: now}
	if _, err := lead.Add(ctx, item.AddInput{Title: "old", Labels: []string{"heritage"}}); err != nil {
		t.Fatal(err)
	}
	reg := &item.Service{Store: st, Config: cfg, Actor: "lead", Now: now}
	if _, err := reg.RegisterLabel(ctx, "repo", "atask", "atask itself"); err != nil {
		t.Fatal(err)
	}
	srv, err := New(ctx, Options{Store: st, Items: svc, Actor: actor, Hosts: []string{host}, Token: token, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	return srv, st
}

func TestMetaDescribesLabels(t *testing.T) {
	srv, _ := newLabelsServer(t, "lead")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/api/meta", nil))
	wantCode(t, w, http.StatusOK)
	meta := decodeJSON[struct {
		Labels []string            `json:"labels"`
		Info   []config.LabelInfo  `json:"label_info"`
		Groups []config.LabelGroup `json:"label_groups"`
		Listed bool                `json:"labels_listed"`
	}](t, w)
	got := map[string]string{}
	for _, in := range meta.Info {
		got[in.Name] = in.Verdict() + " " + in.Desc + " " + in.By + in.Hint
	}
	for name, want := range map[string]string{
		"kaizen":   "names a note on the way of working lead",
		"atask":    "group:repo atask itself lead",
		"keep":     "keep atask keep-open: the thread's session should stay open ",
		"backlog":  "deny  use the status backlog",
		"heritage": "not allowed  ",
		"start":    "post an item made by atask post start ",
	} {
		if got[name] != want {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
	if !meta.Listed || len(meta.Groups) != 1 || meta.Groups[0].Desc != "the repository" || meta.Groups[0].By != "lead" {
		t.Errorf("groups: %+v", meta)
	}
	if strings.Join(meta.Labels, ",") != "heritage" {
		t.Errorf("labels in use: %v", meta.Labels)
	}
}

func TestLabelWrites(t *testing.T) {
	srv, st := newLabelsServer(t, "lead")
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, writeReq("/api/items/1/labels", body))
		return w
	}
	labels := func() string {
		it, err := st.Item(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(it.Labels, ",")
	}
	wantCode(t, post(`{"add":["kaizen, atask"]}`), http.StatusOK)
	if got := labels(); got != "atask,heritage,kaizen" {
		t.Fatalf("labels = %q", got)
	}

	w := post(`{"add":["kaizn"]}`)
	wantCode(t, w, http.StatusBadRequest)
	r := decodeJSON[map[string]string](t, w)
	if !strings.Contains(r["error"], `label "kaizn" is not in [labels]`) || !strings.Contains(r["hint"], "did you mean kaizen?") ||
		!strings.Contains(r["hint"], "atask labels add repo kaizn") || !strings.Contains(r["hint"], "ask the lead") {
		t.Fatalf("%v", r)
	}
	w = post(`{"add":["backlog"]}`)
	wantCode(t, w, http.StatusBadRequest)
	if r := decodeJSON[map[string]string](t, w); r["hint"] != "use the status backlog" {
		t.Fatalf("%v", r)
	}

	wantCode(t, post(`{"remove":["heritage"]}`), http.StatusOK)
	if got := labels(); got != "atask,kaizen" {
		t.Fatalf("labels = %q", got)
	}
	wantCode(t, post(`{}`), http.StatusBadRequest)
	wantCode(t, post(`{"add":["a b"]}`), http.StatusBadRequest)
}
