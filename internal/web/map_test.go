package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

const mapConfig = boardConfig + `
[[assignees.shapes]]
shape = "worker:{repo}/{task}"
desc = "a session at work"

[post]
start = { status = "done" }
question = { status = "waiting", assignee = "lead" }
problem = { status = "open", assignee = "lead" }

[labels]
[[labels.groups]]
name = "repo"
desc = "the repository"
register = ["lead"]
`

type mapItem struct {
	ID       int64        `json:"id"`
	Title    string       `json:"title"`
	Column   string       `json:"column"`
	Due      string       `json:"due"`
	Links    []store.Link `json:"links"`
	Holder   string       `json:"holder"`
	Post     string       `json:"post"`
	Parent   int64        `json:"parent"`
	Children *struct {
		Total int `json:"total"`
		Done  int `json:"done"`
	} `json:"children"`
	BlockedBy []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	} `json:"blocked_by"`
	Work *struct {
		LastPost *struct {
			Kind string `json:"kind"`
		} `json:"last_post"`
		WaitsFor *struct {
			ID       int64  `json:"id"`
			Post     string `json:"post"`
			Assignee string `json:"assignee"`
			Since    string `json:"since"`
		} `json:"waits_for"`
	} `json:"work"`
}

type mapData struct {
	Columns []string  `json:"columns"`
	Items   []mapItem `json:"items"`
	Days    []struct {
		Day   string `json:"day"`
		Count int    `json:"count"`
	} `json:"days"`
	Holders []struct {
		Key  string `json:"key"`
		Kind string `json:"kind"`
		Desc string `json:"desc"`
	} `json:"holders"`
}

func loadMap(t *testing.T, srv *Server) (mapData, map[string]mapItem) {
	t.Helper()
	w := (&fixture{srv: srv}).get("/api/map")
	wantCode(t, w, http.StatusOK)
	m := decodeJSON[mapData](t, w)
	byTitle := map[string]mapItem{}
	for _, it := range m.Items {
		byTitle[it.Title] = it
	}
	return m, byTitle
}

func TestMapPage(t *testing.T) {
	f := newFixture(t, "lead")
	page := f.get("/").Body.String()
	for _, want := range []string{`<section id="map" class="view`, `id="tab-map" href="#view=map"`, `href="/static/map.css"`,
		`id="tab-now"`, `id="tab-timeline"`, `id="tab-items"`, `id="tab-labels"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, name := range []string{"map.js", "map-words.js", "map.css"} {
		wantCode(t, f.get("/static/"+name), http.StatusOK)
	}
	r := writeReq("/api/map", `{}`)
	wantCode(t, f.do(r), http.StatusMethodNotAllowed)
}

func TestMapColumns(t *testing.T) {
	srv := boardServer(t, mapConfig, []item.AddInput{
		{Title: "coordinator has it", Assignee: "lead"},
		{Title: "session has it", Assignee: "worker:web/login", Thread: "web__login"},
		{Title: "nobody has it"},
		{Title: "parked", Status: "backlog", Assignee: "lead"},
		{Title: "to answer", Status: "waiting", Assignee: "lead"},
		{Title: "to check", Status: "review"},
		{Title: "person to do", Assignee: "user"},
		{Title: "person to answer", Status: "waiting", Assignee: "user"},
		{Title: "finished", Status: "done"},
		{Title: "a report", Status: "done", Labels: []string{"start"}},
		{Title: "a problem, fixed", Status: "done", Labels: []string{"problem"}},
		{Title: "dropped", Status: "cancelled"},
		{Title: "which one?", Status: "waiting", Assignee: "lead", Labels: []string{"question"}, Thread: "web__login"},
	})
	m, got := loadMap(t, srv)
	if want := []string{"later", "held", "progress", "answers", "people", "finished"}; !slices.Equal(m.Columns, want) {
		t.Errorf("columns %v, want %v", m.Columns, want)
	}
	for title, col := range map[string]string{
		"coordinator has it": "held", "session has it": "progress", "nobody has it": "later", "parked": "later",
		"to answer": "answers", "to check": "answers", "person to do": "people", "person to answer": "people",
		"finished": "finished", "a problem, fixed": "finished", "which one?": "answers",
	} {
		if got[title].Column != col {
			t.Errorf("%q is in %q, want %q", title, got[title].Column, col)
		}
	}
	for _, title := range []string{"a report", "dropped"} {
		if _, ok := got[title]; ok {
			t.Errorf("%q is on the map", title)
		}
	}
	if len(m.Days) != item.MapDays || m.Days[item.MapDays-1].Day != "2026-12-10" || m.Days[item.MapDays-1].Count != 2 {
		t.Errorf("days %+v", m.Days)
	}
	kinds := map[string]string{}
	for _, h := range m.Holders {
		kinds[h.Key] = h.Kind
	}
	if kinds["user"] != "person" || kinds["lead"] != "coordinator" || kinds["worker:{repo}/{task}"] != "agent" || len(kinds) != 3 {
		t.Errorf("holders %v", kinds)
	}

	ask := got["which one?"]
	w := got["session has it"].Work
	if w == nil || w.WaitsFor == nil || w.WaitsFor.ID != ask.ID || w.WaitsFor.Post != "question" || w.WaitsFor.Assignee != "lead" ||
		w.WaitsFor.Since == "" || w.LastPost == nil || w.LastPost.Kind != "question" {
		t.Errorf("work of the session's item: %+v", w)
	}
	if ask.Post != "question" || got["coordinator has it"].Work != nil {
		t.Errorf("question %+v", ask)
	}
}

func TestMapCoordinator(t *testing.T) {
	fixed := "[assignees.names]\nboss = { desc = \"hands out\" }\nhand = { desc = \"works\" }\n"
	for name, c := range map[string]struct {
		cfg        string
		boss, hand string
	}{
		"no [assignees]":          {"", "progress", "progress"},
		"fixed names only":        {fixed, "progress", "progress"},
		"[post] sends to boss":    {fixed + "[post]\nquestion = { status = \"waiting\", assignee = \"boss\" }\n", "held", "progress"},
		"sessions have a shape":   {fixed + "[[assignees.shapes]]\nshape = \"s:{x}\"\ndesc = \"session\"\n", "held", "held"},
		"[post] before the shape": {fixed + "[[assignees.shapes]]\nshape = \"s:{x}\"\ndesc = \"session\"\n[post]\nquestion = { status = \"waiting\", assignee = \"boss\" }\n", "held", "progress"},
		"only people have shapes": {fixed + "[[assignees.shapes]]\nshape = \"p:{x}\"\nkind = \"person\"\ndesc = \"people\"\n", "progress", "progress"},
	} {
		srv := boardServer(t, c.cfg, []item.AddInput{{Title: "b", Assignee: "boss"}, {Title: "h", Assignee: "hand"}})
		_, got := loadMap(t, srv)
		if got["b"].Column != c.boss || got["h"].Column != c.hand {
			t.Errorf("%s: boss %q, hand %q; want %q, %q", name, got["b"].Column, got["h"].Column, c.boss, c.hand)
		}
	}
}

func TestMapRelations(t *testing.T) {
	part := "- part of: atask-1\n"
	srv := boardServer(t, mapConfig, []item.AddInput{
		{Title: "the whole"},
		{Title: "T1. first", Status: "done", Body: part},
		{Title: "T2. second", Body: part + "- Blocked by: T1"},
		{Title: "T3. third", Status: "backlog", Body: part + "- ブロック: T1、T2（T9 のあと）"},
		{Title: "T4. fourth", Status: "cancelled", Body: part},
		{Title: "T5. fifth", Body: "Part of： atask-1 (see atask-3)\nblocked by: atask-3, atask-2"},
		{Title: "T6. sixth", Body: part + "* ブロック: なし（atask-3 とは別）"},
		{Title: "apart", Body: "see part of: atask-1 in the text\nblocked by: T2\nblocked by: atask-9 itself, atask-99"},
		{Title: "own", Body: "part of: atask-9\nblocked by: atask-9"},
	})
	_, got := loadMap(t, srv)
	if c := got["the whole"].Children; c == nil || c.Total != 5 || c.Done != 1 {
		t.Errorf("children of the whole: %+v, want 1 of 5 (the cancelled one is not counted)", c)
	}
	if got["own"].Children != nil || got["apart"].Parent != 0 || got["T5. fifth"].Parent != 1 {
		t.Errorf("parents: own %+v, apart %+v, T5 %+v", got["own"], got["apart"], got["T5. fifth"])
	}
	for title, want := range map[string]string{
		"T2. second": "", "T3. third": "T2. second", "T5. fifth": "T2. second", "T6. sixth": "", "apart": "own", "own": "",
	} {
		var blockers []string
		for _, b := range got[title].BlockedBy {
			blockers = append(blockers, b.Title)
		}
		if s := strings.Join(blockers, ", "); s != want {
			t.Errorf("%q is blocked by %q, want %q", title, s, want)
		}
	}

	ctx := context.Background()
	if _, err := srv.opt.Items().Done(ctx, got["T2. second"].ID, item.CloseInput{}); err != nil {
		t.Fatal(err)
	}
	_, got = loadMap(t, srv)
	if c := got["the whole"].Children; c.Done != 2 {
		t.Errorf("done children after one more: %+v", c)
	}
	if b := got["T3. third"].BlockedBy; len(b) != 0 {
		t.Errorf("still blocked by %v after the blocker was done", b)
	}
}

func TestMapDueAndLinks(t *testing.T) {
	srv := boardServer(t, mapConfig, []item.AddInput{
		{Title: "with both", Due: "2026-12-24", Links: []store.Link{{URL: "https://example.com/pull/5", Name: "PR 5"}}},
		{Title: "with none"},
	})
	_, got := loadMap(t, srv)
	if it := got["with both"]; it.Due != "2026-12-24" || len(it.Links) != 1 || it.Links[0].Name != "PR 5" {
		t.Errorf("due and links: %+v", it)
	}
	if it := got["with none"]; it.Due != "" || it.Links == nil {
		t.Errorf("links is null without links: %+v", it)
	}
}

func TestMapTitleIsText(t *testing.T) {
	title := `<img src=x onerror="alert(1)"><b>bold</b>`
	srv := boardServer(t, mapConfig, []item.AddInput{{Title: title, Assignee: "user"}})
	_, body := get(srv, "/api/map")
	if strings.Contains(body, "<") {
		t.Errorf("markup in the response: %s", body)
	}
	if _, got := loadMap(t, srv); got[title].ID != 1 {
		t.Errorf("the title changed: %v", got)
	}
	_, js := get(srv, "/static/map.js")
	for _, bad := range []string{"outerHTML", "DOMParser", "createContextualFragment", "document.write", "setHTML"} {
		if strings.Contains(js, bad) {
			t.Errorf("map.js has %s", bad)
		}
	}
}
