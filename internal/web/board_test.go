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

// boardServer is a server on a new database with the config and the items.
func boardServer(t *testing.T, cfgText string, items []item.AddInput) *Server {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	if err := config.Parse(cfgText, &cfg); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 10, 9, 0, 0, 0, time.FixedZone("", 9*3600))
	svc := func() *item.Service {
		return &item.Service{Store: st, Config: cfg, Actor: "lead", Now: func() time.Time { clock = clock.Add(time.Minute); return clock }}
	}
	for _, in := range items {
		if _, err := svc().Add(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := New(ctx, Options{Store: st, Items: svc, Actor: "lead", Hosts: []string{host}, Token: token, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	return srv
}

func get(srv *Server, path string) (int, string) {
	f := &fixture{srv: srv}
	w := f.get(path)
	return w.Code, w.Body.String()
}

const boardConfig = `
[status.backlog]
kind = "parked"
desc = "not now"

[assignees.names]
user = { kind = "person", desc = "the human" }
lead = { desc = "the coordinator" }
`

func TestBoardAPI(t *testing.T) {
	srv := boardServer(t, boardConfig, []item.AddInput{
		{Title: "answer me", Status: "waiting", Assignee: "user", Body: "long text that the board leaves out"},
		{Title: "check it", Status: "review", Assignee: "lead", Labels: []string{"x"}},
		{Title: "doing it", Assignee: "lead"},
		{Title: "nobody's", Labels: []string{"x"}},
		{Title: "later", Status: "backlog"},
		{Title: "finished", Status: "done", Assignee: "user"},
	})
	code, body := get(srv, "/api/board")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	f := &fixture{t: t, srv: srv}
	b := decodeJSON[item.Board](t, f.get("/api/board"))
	if strings.Join(b.People, ",") != "user" || len(b.Sections) != 3 || len(b.NotAssigned) != 1 ||
		len(b.Parked) != 1 || b.Parked[0].Status != "backlog" || b.Parked[0].Count != 1 {
		t.Fatalf("board = %+v", b)
	}
	counts := map[string]int{}
	for _, s := range b.Sections {
		counts[s.Key] = s.Count
	}
	if counts["people"] != 1 || counts["answers"] != 1 || counts["progress"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	if g := b.Sections[0].Groups[0]; g.Assignee != "user" || !g.Person || !g.Allowed || g.Items[0].Title != "answer me" {
		t.Fatalf("people group = %+v", g)
	}
	if strings.Contains(body, "long text") || strings.Contains(body, `"body"`) {
		t.Errorf("the board carries descriptions: %s", body)
	}
	// ?label= keeps the items with the label, as atask board -l does
	b = decodeJSON[item.Board](t, f.get("/api/board?label=x"))
	if b.Sections[0].Count != 0 || b.Sections[1].Count != 1 || len(b.NotAssigned) != 1 {
		t.Fatalf("board?label=x = %+v", b)
	}
}

func TestPageOpensOnTheBoardWhenThereIsAPerson(t *testing.T) {
	for _, tc := range []struct{ cfg, want string }{
		{boardConfig, "board"},
		{"[assignees.names]\nlead = { desc = \"the coordinator\" }\n", "list"},
		{"", "list"},
	} {
		srv := boardServer(t, tc.cfg, nil)
		_, body := get(srv, "/")
		if want := `<meta name="atask-view" content="` + tc.want + `">`; !strings.Contains(body, want) {
			t.Errorf("%q: page lacks %s", tc.cfg, want)
		}
	}
	srv := boardServer(t, "", nil)
	_, js := get(srv, "/static/app.js")
	// Bookmarks of the list (#assignee=user) still open the list.
	if !strings.Contains(js, "FILTERS.some((k) => state[k]) ? 'list'") {
		t.Error("app.js no longer opens filter-only addresses on the list")
	}
}
