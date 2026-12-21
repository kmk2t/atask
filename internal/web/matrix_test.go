package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/item"
)

const matrixConfig = boardConfig + `
[labels]
[[labels.groups]]
name = "repo"
desc = "the repository"
register = ["lead"]
[[labels.groups]]
name = "area"
desc = "the part of the product"
register = ["lead"]
`

func TestMatrixAPI(t *testing.T) {
	srv := boardServer(t, matrixConfig, nil)
	ctx := context.Background()
	svc := srv.opt.Items()
	for _, r := range [][3]string{{"repo", "web", "the web page"}, {"repo", "api", "the API"}, {"repo", "cli", "the command"}, {"area", "backend", "server side"}} {
		if _, err := svc.RegisterLabel(ctx, r[0], r[1], r[2]); err != nil {
			t.Fatal(err)
		}
	}
	for _, in := range []item.AddInput{
		{Title: "build", Assignee: "lead", Labels: []string{"web"}},
		{Title: "ask", Status: "waiting", Assignee: "user", Labels: []string{"web", "backend"}},
		{Title: "later", Status: "backlog", Labels: []string{"api"}},
		{Title: "shipped", Status: "done", Labels: []string{"cli"}},
		{Title: "no label"},
	} {
		if _, err := svc.Add(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture{t: t, srv: srv}

	type row struct {
		Label  string         `json:"label"`
		Desc   string         `json:"desc"`
		Counts map[string]int `json:"counts"`
		People int            `json:"people"`
		Closed int            `json:"closed"`
	}
	type matrix struct {
		Group    string   `json:"group"`
		Groups   []string `json:"groups"`
		Statuses []string `json:"statuses"`
		Rows     []row    `json:"rows"`
		None     row      `json:"none"`
		Totals   row      `json:"totals"`
	}
	load := func(query string) matrix {
		t.Helper()
		w := f.get("/api/matrix" + query)
		wantCode(t, w, http.StatusOK)
		return decodeJSON[matrix](t, w)
	}
	labels := func(m matrix) string {
		var out []string
		for _, r := range m.Rows {
			out = append(out, r.Label)
		}
		return strings.Join(out, ",")
	}

	m := load("")
	if m.Group != "repo" || strings.Join(m.Groups, ",") != "repo,area" ||
		strings.Join(m.Statuses, ",") != "waiting,review,open,backlog" {
		t.Errorf("no group asked: %+v", m)
	}
	if labels(m) != "web,api" {
		t.Errorf("rows = %s (cli has nothing unfinished, and without since nothing closed counts)", labels(m))
	}
	if w := m.Rows[0]; w.Desc != "the web page" || w.People != 1 || w.Counts["open"] != 1 || w.Counts["waiting"] != 1 {
		t.Errorf("web row: %+v", w)
	}
	if m.None.Counts["open"] != 1 || m.Totals.Counts["open"] != 2 || m.Totals.Counts["waiting"] != 1 || m.Totals.People != 1 {
		t.Errorf("none %+v, totals %+v", m.None, m.Totals)
	}

	m = load("?group=area")
	if m.Group != "area" || labels(m) != "backend" || m.Rows[0].People != 1 {
		t.Errorf("area: %+v", m)
	}

	m = load("?group=repo&since=2026-12-10")
	if labels(m) != "web,api,cli" || m.Rows[2].Closed != 1 || m.Totals.Closed != 1 {
		t.Errorf("since: rows %s, %+v", labels(m), m.Totals)
	}
	if m = load("?since=2099-01-01"); m.Totals.Closed != 0 || labels(m) != "web,api" {
		t.Errorf("a later since: %+v", m)
	}

	for _, q := range []string{"?group=nope", "?group=Repo", "?since=x", "?since=2026-13-01"} {
		w := f.get("/api/matrix" + q)
		wantCode(t, w, http.StatusBadRequest)
		if e := decodeJSON[map[string]string](t, w)["error"]; e == "" {
			t.Errorf("%s: no error text", q)
		}
	}
	if hint := decodeJSON[map[string]string](t, f.get("/api/matrix?group=nope"))["hint"]; !strings.Contains(hint, "repo, area") {
		t.Errorf("the hint should name the groups: %q", hint)
	}
}

func TestMatrixAPIWithoutGroups(t *testing.T) {
	srv := boardServer(t, boardConfig, []item.AddInput{
		{Title: "a", Labels: []string{"bug"}},
		{Title: "b", Assignee: "user", Labels: []string{"bug", "docs", "start"}},
	})
	f := &fixture{t: t, srv: srv}
	w := f.get("/api/matrix")
	wantCode(t, w, http.StatusOK)
	m := decodeJSON[struct {
		Group  string `json:"group"`
		Groups []string
		Rows   []struct {
			Label  string `json:"label"`
			People int    `json:"people"`
		} `json:"rows"`
	}](t, w)
	if m.Group != "" || len(m.Groups) != 0 || len(m.Rows) != 2 || m.Rows[0].Label != "bug" || m.Rows[0].People != 1 || m.Rows[1].Label != "docs" {
		t.Errorf("%+v", m)
	}
	wantCode(t, f.get("/api/matrix?group=repo"), http.StatusBadRequest)
}

func TestMatrixClosedTodayMatchesItems(t *testing.T) {
	srv := boardServer(t, matrixConfig, nil)
	f := &fixture{t: t, srv: srv}
	ctx := context.Background()
	svc := srv.opt.Items()
	if _, err := svc.RegisterLabel(ctx, "repo", "web", "the web page"); err != nil {
		t.Fatal(err)
	}
	add := func(title, status string, labels ...string) int64 {
		t.Helper()
		id, err := svc.Add(ctx, item.AddInput{Title: title, Status: status, Labels: labels})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	zone := time.FixedZone("", 9*3600)
	svc.Now = func() time.Time { return time.Date(2026, 12, 9, 23, 59, 59, 0, zone) }
	old := add("closed yesterday", "done", "web")
	svc.Now = func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, zone) }
	if _, err := svc.Comment(ctx, old, "a follow-up today"); err != nil {
		t.Fatal(err)
	}
	done := add("done today", "done", "web")
	cancelled := add("cancelled today", "cancelled")
	add("still open", "open", "web")

	const day = "2026-12-10"
	w := f.get("/api/matrix?group=repo&since=" + day)
	wantCode(t, w, http.StatusOK)
	m := decodeJSON[item.Matrix](t, w)
	if len(m.Rows) != 1 || m.Rows[0].Label != "web" {
		t.Fatalf("matrix rows = %+v", m.Rows)
	}
	for _, tc := range []struct {
		name, query string
		count       int
		ids         []int64
	}{
		{"label", "label=web&closed_since=" + day, m.Rows[0].Closed, []int64{done}},
		{"total", "closed_since=" + day, m.Totals.Closed, []int64{done, cancelled}},
		{"updated since", "label=web&since=" + day, 2, []int64{old, done}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.get("/api/items?status=closed&" + tc.query)
			wantCode(t, w, http.StatusOK)
			got := decodeJSON[struct {
				Items []listItem `json:"items"`
				Total int        `json:"total"`
			}](t, w)
			var ids []int64
			for _, it := range got.Items {
				ids = append(ids, it.ID)
			}
			slices.Sort(ids)
			if got.Total != tc.count || !slices.Equal(ids, tc.ids) {
				t.Errorf("got total %d and IDs %v, want %d and %v", got.Total, ids, tc.count, tc.ids)
			}
		})
	}
	wantCode(t, f.get("/api/items?status=closed&closed_since=2026-02-30"), http.StatusBadRequest)
}
