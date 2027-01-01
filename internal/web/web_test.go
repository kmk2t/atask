package web

import (
	"context"
	"encoding/json"
	"io/fs"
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

const (
	host  = "127.0.0.1:7362"
	token = "test-token"
)

type fixture struct {
	t       *testing.T
	st      *store.Store
	srv     *Server
	backups int
	actor   string
}

func newFixture(t *testing.T, actor string) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	err = config.Parse(`
[status.backlog]
kind = "parked"
desc = "not now"

[policy]
guard_labels = ["feature"]
[policy.roles.worker]
guarded = true
deny = ["add", "edit", "done", "cancel", "reopen"]
[policy.roles.guest]
deny = ["report"]
[policy.roles.interactive]
guarded = true
`, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, st: st, actor: actor}
	clock := time.Date(2026, 12, 10, 9, 0, 0, 0, time.FixedZone("", 9*3600))
	svc := func() *item.Service {
		return &item.Service{Store: st, Config: cfg, Actor: f.actor, BeforeWrite: func(time.Time) { f.backups++ },
			Now: func() time.Time { clock = clock.Add(time.Minute); return clock }}
	}
	lead := &item.Service{Store: st, Config: cfg, Actor: "lead", Now: svc().Now}
	for _, in := range []item.AddInput{
		{Title: "first", Priority: 2, Assignee: "lead", Labels: []string{"bug"}, Thread: "a"},
		{Title: "second", Status: "waiting", Thread: "b", Body: "needle in the body"},
		{Title: "third", Status: "done"},
		{Title: "feature item", Labels: []string{"feature"}, Thread: "a"},
	} {
		if _, err := lead.Add(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	f.srv, err = New(ctx, Options{Store: st, Items: svc, Actor: actor, Hosts: []string{host, "localhost:7362"}, Token: token, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.srv.Close() })
	return f
}

func (f *fixture) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w
}

func (f *fixture) get(path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "http://"+host+path, nil)
	return f.do(r)
}

func (f *fixture) post(path, body string) *httptest.ResponseRecorder {
	return f.do(writeReq(path, body))
}

func writeReq(path, body string) *http.Request {
	r := httptest.NewRequest("POST", "http://"+host+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(TokenHeader, token)
	r.Header.Set("Origin", "http://"+host)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return r
}

func (f *fixture) item(id int64) store.Item {
	f.t.Helper()
	it, err := f.st.Item(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return it
}

func decodeJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return v
}

func wantCode(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("status %d, want %d: %s", w.Code, code, w.Body)
	}
}

func TestRefusesOtherHosts(t *testing.T) {
	f := newFixture(t, "lead")
	for _, h := range []string{"evil.example", "evil.example:7362", "127.0.0.1:9999", "0.0.0.0:7362", ""} {
		r := httptest.NewRequest("GET", "http://"+host+"/api/items", nil)
		r.Host = h
		w := f.do(r)
		wantCode(t, w, http.StatusMisdirectedRequest)
		r = writeReq("/api/items/1/done", `{}`)
		r.Host = h
		wantCode(t, f.do(r), http.StatusMisdirectedRequest)
	}
	if it := f.item(1); it.Status != "open" {
		t.Fatalf("item 1 is %s", it.Status)
	}
	for _, h := range []string{host, "localhost:7362", "LOCALHOST:7362"} {
		r := httptest.NewRequest("GET", "http://"+host+"/api/items", nil)
		r.Host = h
		wantCode(t, f.do(r), http.StatusOK)
	}
}

func TestRefusesCrossSiteWrites(t *testing.T) {
	f := newFixture(t, "lead")
	cases := map[string]func(r *http.Request){
		"no token":           func(r *http.Request) { r.Header.Del(TokenHeader) },
		"wrong token":        func(r *http.Request) { r.Header.Set(TokenHeader, "guess") },
		"cross-site fetch":   func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"same-site fetch":    func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
		"other origin":       func(r *http.Request) { r.Header.Del("Sec-Fetch-Site"); r.Header.Set("Origin", "http://evil.example") },
		"null origin":        func(r *http.Request) { r.Header.Del("Sec-Fetch-Site"); r.Header.Set("Origin", "null") },
		"form post":          func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") },
		"text/plain post":    func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"no content type":    func(r *http.Request) { r.Header.Del("Content-Type") },
		"token in the query": func(r *http.Request) { r.Header.Del(TokenHeader); r.URL.RawQuery = "token=" + token },
	}
	want := map[string]int{
		"form post": http.StatusUnsupportedMediaType, "text/plain post": http.StatusUnsupportedMediaType,
		"no content type": http.StatusUnsupportedMediaType,
	}
	for name, change := range cases {
		for _, path := range []string{"/api/items/1/done", "/api/items/1/comment", "/api/items/1/report", "/api/items/1/status", "/api/items/1/priority",
			"/api/items/1/due", "/api/items/1/links"} {
			body := map[string]string{
				"/api/items/1/done": `{"note":"x"}`, "/api/items/1/comment": `{"body":"x"}`, "/api/items/1/report": `{"body":"x"}`,
				"/api/items/1/status": `{"status":"review"}`, "/api/items/1/priority": `{"priority":9}`,
				"/api/items/1/due": `{"due":"2026-12-24"}`, "/api/items/1/links": `{"add":[{"url":"https://example.com/"}]}`,
			}[path]
			r := writeReq(path, body)
			change(r)
			w := f.do(r)
			code := want[name]
			if code == 0 {
				code = http.StatusForbidden
			}
			if w.Code != code {
				t.Errorf("%s %s: status %d, want %d: %s", name, path, w.Code, code, w.Body)
			}
		}
	}
	it := f.item(1)
	if it.Status != "open" || it.Priority != 2 || it.Report != "" || it.Due != "" || len(it.Links) != 0 || f.backups != 0 {
		t.Fatalf("something was written: %+v, backups %d", it, f.backups)
	}
	if c, _ := f.st.Comments(context.Background(), 1); len(c) != 0 {
		t.Fatalf("comments written: %v", c)
	}
	wantCode(t, f.get("/api/items/1/done"), http.StatusMethodNotAllowed)
	r := writeReq("/api/items", `{}`)
	wantCode(t, f.do(r), http.StatusMethodNotAllowed)
}

func TestSecurityHeaders(t *testing.T) {
	f := newFixture(t, "lead")
	for _, path := range []string{"/", "/api/items", "/static/app.js"} {
		w := f.get(path)
		wantCode(t, w, http.StatusOK)
		h := w.Header()
		csp := h.Get("Content-Security-Policy")
		for _, part := range []string{"script-src 'self'", "frame-ancestors 'none'", "require-trusted-types-for 'script'"} {
			if !strings.Contains(csp, part) {
				t.Errorf("%s: CSP %q lacks %q", path, csp, part)
			}
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: headers %v", path, h)
		}
		if h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: CORS header set", path)
		}
	}
}

func TestPage(t *testing.T) {
	f := newFixture(t, "lead")
	w := f.get("/")
	wantCode(t, w, http.StatusOK)
	body := w.Body.String()
	if !strings.Contains(body, `<meta name="atask-token" content="`+token+`">`) ||
		!strings.Contains(body, `<meta name="atask-interval" content="1000">`) {
		t.Fatalf("page lacks the token or the interval:\n%s", body)
	}
	for _, name := range []string{"app.js", "api.js", "dom.js", "now.js", "items.js", "detail.js", "timeline.js", "labels.js"} {
		w := f.get("/static/" + name)
		wantCode(t, w, http.StatusOK)
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("%s served as %q", name, ct)
		}
	}
	sources := map[string]string{"index.html": body}
	scripts, err := fs.Glob(staticFS, "static/*.js")
	if err != nil || len(scripts) == 0 {
		t.Fatal(scripts, err)
	}
	for _, p := range scripts {
		sources[p] = f.get("/" + p).Body.String()
	}
	for name, src := range sources {
		for _, bad := range []string{"style=", "innerHTML", "insertAdjacentHTML"} {
			if strings.Contains(src, bad) {
				t.Errorf("%s has %s", name, bad)
			}
		}
		if strings.Contains(src, "'#' + it.id") || strings.Contains(src, "`#${") || strings.Contains(src, "'#' + id") {
			t.Errorf("%s writes an item number with #", name)
		}
	}
	if !strings.Contains(sources["static/dom.js"], "const ref = (id) => 'atask-' + id;") {
		t.Errorf("dom.js does not write item numbers as atask-N")
	}
	wantCode(t, f.get("/nope"), http.StatusNotFound)
}

func TestList(t *testing.T) {
	f := newFixture(t, "lead")
	type list struct {
		Items []map[string]any `json:"items"`
		Total int              `json:"total"`
	}
	ids := func(path string) []int {
		t.Helper()
		w := f.get(path)
		wantCode(t, w, http.StatusOK)
		l := decodeJSON[list](t, w)
		var out []int
		for _, it := range l.Items {
			if _, ok := it["body"]; ok {
				t.Fatalf("%s: the list carries bodies", path)
			}
			out = append(out, int(it["id"].(float64)))
		}
		return out
	}
	for path, want := range map[string][]int{
		"/api/items":                      {1, 4, 2},
		"/api/items?status=closed":        {3},
		"/api/items?status=all":           {1, 4, 3, 2},
		"/api/items?status=waiting,done":  {3, 2},
		"/api/items?assignee=lead":        {1},
		"/api/items?assignee=":            {4, 2},
		"/api/items?label=bug":            {1},
		"/api/items?thread=a":             {1, 4},
		"/api/items?thread=":              nil,
		"/api/items?q=NEEDLE":             {2},
		"/api/items?status=all&limit=2":   {1, 4},
		"/api/items?status=all&thread=a":  {1, 4},
		"/api/items?label=feature&q=item": {4},
	} {
		if got := ids(path); !equal(got, want) {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
	l := decodeJSON[list](t, f.get("/api/items?status=all&limit=2"))
	if l.Total != 4 {
		t.Errorf("total %d", l.Total)
	}
	wantCode(t, f.get("/api/items?status=-nope"), http.StatusBadRequest)
	wantCode(t, f.get("/api/items?limit=0"), http.StatusBadRequest)

	wantCode(t, f.post("/api/items/2/comment", `{"body":"later"}`), http.StatusOK)
	day := f.item(2).UpdatedAt
	if got := ids("/api/items?status=all&since=" + day[:10]); !equal(got, []int{1, 2, 4, 3}) {
		t.Errorf("since the day: %v", got)
	}
	if got := ids("/api/items?status=all&since=" + strings.ReplaceAll(day, "+", "%2B")); !equal(got, []int{2}) {
		t.Errorf("since %s: %v", day, got)
	}
	if got := ids("/api/items?status=all&since=2099-01-01"); len(got) != 0 {
		t.Errorf("since 2099: %v", got)
	}
	wantCode(t, f.get("/api/items?since=x"), http.StatusBadRequest)
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestShowAndMeta(t *testing.T) {
	f := newFixture(t, "lead")
	wantCode(t, f.post("/api/items/2/comment", `{"body":"a reply"}`), http.StatusOK)
	w := f.get("/api/items/2")
	wantCode(t, w, http.StatusOK)
	got := decodeJSON[struct {
		Title    string          `json:"title"`
		Body     string          `json:"body"`
		Comments []store.Comment `json:"comments"`
	}](t, w)
	if got.Title != "second" || got.Body != "needle in the body" || len(got.Comments) != 1 || got.Comments[0].Body != "a reply" ||
		got.Comments[0].Author != "lead" {
		t.Fatalf("%+v", got)
	}
	missing := f.get("/api/items/99")
	wantCode(t, missing, http.StatusNotFound)
	if !strings.Contains(missing.Body.String(), "item atask-99 not found") {
		t.Errorf("404 body = %s", missing.Body)
	}
	wantCode(t, f.get("/api/items/x"), http.StatusBadRequest)

	meta := decodeJSON[map[string]any](t, f.get("/api/meta"))
	if meta["actor"] != "lead" || len(meta["threads"].([]any)) != 2 || len(meta["labels"].([]any)) != 2 ||
		len(meta["assignees"].([]any)) != 1 || len(meta["statuses"].([]any)) != 6 {
		t.Fatalf("%v", meta)
	}
}

func TestParkedStatuses(t *testing.T) {
	f := newFixture(t, "lead")
	type status struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Desc string `json:"desc"`
	}
	metaStatuses := func() []status {
		return decodeJSON[struct {
			Statuses []status `json:"statuses"`
		}](t, f.get("/api/meta")).Statuses
	}
	got := metaStatuses()
	if len(got) != 6 || got[0] != (status{"open", "built-in", "To do: the assignee moves it forward."}) ||
		got[5] != (status{"backlog", "parked", "not now"}) {
		t.Fatalf("meta statuses = %+v", got)
	}

	wantCode(t, f.post("/api/items/2/status", `{"status":"backlog"}`), http.StatusOK)
	if it := f.item(2); it.Status != "backlog" || it.ClosedAt != nil {
		t.Fatalf("%+v", it)
	}
	ids := func(path string) []int {
		t.Helper()
		var out []int
		for _, it := range decodeJSON[struct {
			Items []listItem `json:"items"`
		}](t, f.get(path)).Items {
			out = append(out, int(it.ID))
		}
		return out
	}
	for path, want := range map[string][]int{
		"/api/items":                     {1, 4},
		"/api/items?status=backlog":      {2},
		"/api/items?status=open,backlog": {1, 2, 4},
		"/api/items?status=all":          {1, 2, 4, 3},
		"/api/items?status=gone":         nil,
	} {
		if g := ids(path); !equal(g, want) {
			t.Errorf("%s: %v, want %v", path, g, want)
		}
	}

	err := f.st.Write(context.Background(), func(tx *store.Tx) error {
		_, err := tx.InsertItem(store.Item{Title: "old", Status: "gone", CreatedAt: "t", UpdatedAt: "t"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := metaStatuses(); len(got) != 7 || got[6] != (status{"gone", "not in config", ""}) {
		t.Fatalf("meta statuses = %+v", got)
	}
	if g := ids("/api/items?status=gone"); !equal(g, []int{5}) {
		t.Errorf("status=gone: %v", g)
	}
	w := f.post("/api/items/2/status", `{"status":"gone"}`)
	wantCode(t, w, http.StatusBadRequest)
	if !strings.Contains(w.Body.String(), "statuses: open, waiting, review, done, cancelled, backlog (see: atask statuses)") {
		t.Errorf("refusal: %s", w.Body)
	}
	wantCode(t, f.post("/api/items/5/priority", `{"priority":1}`), http.StatusOK)
	wantCode(t, f.post("/api/items/5/status", `{"status":"open"}`), http.StatusOK)
}

func TestWrites(t *testing.T) {
	f := newFixture(t, "lead")
	ctx := context.Background()
	version := func() int64 { return int64(decodeJSON[map[string]float64](t, f.get("/api/version"))["version"]) }
	v0 := version()

	w := f.post("/api/items/1/done", `{"note":"finished it"}`)
	wantCode(t, w, http.StatusOK)
	if r := decodeJSON[map[string]any](t, w); r["changed"] != true {
		t.Fatalf("%v", r)
	}
	if it := f.item(1); it.Status != "done" || it.ClosedAt == nil {
		t.Fatalf("%+v", it)
	}
	c, _ := f.st.Comments(ctx, 1)
	if len(c) != 1 || c[0].Body != "finished it" || c[0].Author != "lead" {
		t.Fatalf("%+v", c)
	}
	if version() == v0 {
		t.Fatal("version did not move after a write")
	}
	w = f.post("/api/items/1/done", `{"note":"again"}`)
	if r := decodeJSON[map[string]any](t, w); r["changed"] != false {
		t.Fatalf("%v", r)
	}
	if c, _ := f.st.Comments(ctx, 1); len(c) != 1 {
		t.Fatalf("%+v", c)
	}

	wantCode(t, f.post("/api/items/2/status", `{"status":"review"}`), http.StatusOK)
	if it := f.item(2); it.Status != "review" {
		t.Fatalf("%+v", it)
	}
	wantCode(t, f.post("/api/items/1/status", `{"status":"open"}`), http.StatusOK)
	if it := f.item(1); it.Status != "open" || it.ClosedAt != nil {
		t.Fatalf("%+v", it)
	}
	wantCode(t, f.post("/api/items/2/priority", `{"priority":3}`), http.StatusOK)
	if it := f.item(2); it.Priority != 3 {
		t.Fatalf("%+v", it)
	}
	wantCode(t, f.post("/api/items/2/priority", `{"priority":0}`), http.StatusOK)
	if it := f.item(2); it.Priority != 0 {
		t.Fatalf("%+v", it)
	}
	wantCode(t, f.post("/api/items/3/comment", `{"body":"note on a closed one"}`), http.StatusOK)
	if f.backups == 0 {
		t.Fatal("the daily backup hook was not called")
	}

	for path, body := range map[string]string{
		"/api/items/2/status":   `{"status":"nope"}`,
		"/api/items/2/priority": `{"priority":-1}`,
		"/api/items/2/comment":  `{"body":"  "}`,
	} {
		wantCode(t, f.post(path, body), http.StatusBadRequest)
	}
	for _, body := range []string{`{"status":"done","title":"x"}`, `{}`, `[]`, `not json`, `{"status":1}`} {
		wantCode(t, f.post("/api/items/2/status", body), http.StatusBadRequest)
	}
	wantCode(t, f.post("/api/items/2/title", `{"title":"x"}`), http.StatusNotFound)
	wantCode(t, f.do(func() *http.Request { r := writeReq("/api/items/2", ``); r.Method = "DELETE"; return r }()), http.StatusMethodNotAllowed)
	wantCode(t, f.post("/api/items/99/done", `{}`), http.StatusNotFound)
	if it := f.item(2); it.Title != "second" || it.Status != "review" {
		t.Fatalf("%+v", it)
	}
}

func TestWritesFollowThePolicy(t *testing.T) {
	f := newFixture(t, "worker")
	wantCode(t, f.post("/api/items/1/done", `{}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/1/status", `{"status":"review"}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/1/priority", `{"priority":1}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/1/comment", `{"body":"ok"}`), http.StatusOK)
	if it := f.item(1); it.Status != "open" || it.Priority != 2 {
		t.Fatalf("%+v", it)
	}
	w := f.post("/api/items/1/done", `{}`)
	if r := decodeJSON[map[string]string](t, w); !strings.Contains(r["error"], "worker") {
		t.Fatalf("%v", r)
	}

	f = newFixture(t, "interactive")
	wantCode(t, f.post("/api/items/4/done", `{}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/4/priority", `{"priority":1}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/4/status", `{"status":"done"}`), http.StatusForbidden)
	wantCode(t, f.post("/api/items/4/status", `{"status":"review"}`), http.StatusOK)
	wantCode(t, f.post("/api/items/4/comment", `{"body":"please check"}`), http.StatusOK)
	wantCode(t, f.post("/api/items/1/done", `{}`), http.StatusOK)
	if it := f.item(4); it.Status != "review" {
		t.Fatalf("%+v", it)
	}
}

func TestNewRefusesAnEmptyToken(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := New(context.Background(), Options{Store: st, Hosts: []string{host}}); err == nil {
		t.Fatal("no error for an empty token")
	}
}
