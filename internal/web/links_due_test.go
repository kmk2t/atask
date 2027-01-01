package web

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func TestLinksAndDue(t *testing.T) {
	f := newFixture(t, "lead")
	wantCode(t, f.post("/api/items/1/due", `{"due":"2026-12-24"}`), http.StatusOK)
	wantCode(t, f.post("/api/items/2/due", `{"due":"2026-12-10"}`), http.StatusOK)
	wantCode(t, f.post("/api/items/1/links",
		`{"add":[{"url":"https://example.com/pull/5","name":"PR 5"},{"url":"https://example.com/notes"}]}`), http.StatusOK)
	links := []store.Link{{URL: "https://example.com/pull/5", Name: "PR 5"}, {URL: "https://example.com/notes"}}

	type listing struct {
		Items []item.BoardItem `json:"items"`
	}
	show := decodeJSON[store.Item](t, f.get("/api/items/1"))
	if show.Due != "2026-12-24" || !reflect.DeepEqual(show.Links, links) {
		t.Fatalf("show = %+v", show)
	}
	ids := func(query string) []int64 {
		t.Helper()
		w := f.get("/api/items?" + query)
		wantCode(t, w, http.StatusOK)
		out := []int64{}
		for _, it := range decodeJSON[listing](t, w).Items {
			out = append(out, it.ID)
			if it.ID == 1 && (it.Due != show.Due || !reflect.DeepEqual(it.Links, links)) {
				t.Errorf("item 1 in the list = %+v", it)
			}
			if it.Links == nil {
				t.Errorf("item %d in the list: links is null", it.ID)
			}
		}
		return out
	}
	for query, want := range map[string][]int64{
		"sort=due":                   {2, 1, 4},
		"due_by=2026-12-10":          {2},
		"due_by=2026-12-31&sort=due": {2, 1},
		"due_by=2026-12-09":          {},
	} {
		if got := ids(query); !reflect.DeepEqual(got, want) {
			t.Errorf("?%s = %v, want %v", query, got, want)
		}
	}
	for _, query := range []string{"due_by=today", "due_by=2026-02-30", "sort=title"} {
		wantCode(t, f.get("/api/items?"+query), http.StatusBadRequest)
	}

	for path, bodies := range map[string][]string{
		"/api/items/1/due": {`{}`, `{"due":"2026-02-30"}`, `{"due":"soon"}`, `{"due":5}`, `{"day":"2026-12-24"}`},
		"/api/items/1/links": {`{}`, `{"add":[]}`, `{"add":[{"url":"javascript:alert(1)"}]}`, `{"add":[{"url":"https://example.com/a b"}]}`,
			`{"add":[{"url":"https://ok.example/"},{"url":"data:text/html,x"}]}`, `{"add":["https://example.com/"]}`},
	} {
		for _, body := range bodies {
			if w := f.post(path, body); w.Code != http.StatusBadRequest {
				t.Errorf("%s %s: status %d: %s", path, body, w.Code, w.Body)
			}
		}
	}
	if it := f.item(1); it.Due != show.Due || !reflect.DeepEqual(it.Links, links) {
		t.Fatalf("written after a refusal: %+v", it)
	}

	wantCode(t, f.post("/api/items/1/links", `{"remove":["https://example.com/pull/5"]}`), http.StatusOK)
	wantCode(t, f.post("/api/items/1/due", `{"due":""}`), http.StatusOK)
	if it := f.item(1); it.Due != "" || !reflect.DeepEqual(it.Links, links[1:]) {
		t.Fatalf("after taking off = %+v", it)
	}
	wantCode(t, f.post("/api/items/99/due", `{"due":""}`), http.StatusNotFound)
}

func TestLinksAndDueFollowThePolicy(t *testing.T) {
	for _, actor := range []string{"worker", "interactive"} {
		f := newFixture(t, actor)
		wantCode(t, f.post("/api/items/4/due", `{"due":"2026-12-24"}`), http.StatusForbidden)
		wantCode(t, f.post("/api/items/4/links", `{"add":[{"url":"https://example.com/"}]}`), http.StatusForbidden)
		if it := f.item(4); it.Due != "" || len(it.Links) != 0 {
			t.Fatalf("%s wrote %+v", actor, it)
		}
	}
}
