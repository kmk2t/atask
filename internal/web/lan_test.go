package web

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/store"
)

const (
	lanHost   = "192.168.1.5:7362"
	lanToken  = "lan-token"
	lanCookie = "atask_lan_7362"
)

func newLANFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t, "lead")
	srv, err := New(context.Background(), Options{Store: f.st, Items: f.srv.opt.Items, Actor: "lead",
		Hosts: []string{host, "localhost:7362"}, Token: token, Interval: time.Second,
		LANHosts: []string{lanHost}, LANToken: lanToken})
	if err != nil {
		t.Fatal(err)
	}
	f.srv.Close()
	f.srv = srv
	t.Cleanup(func() { srv.Close() })
	return f
}

func (f *fixture) lan(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.srv.LAN().ServeHTTP(w, r)
	return w
}

func lanGet(path, cookie string) *http.Request {
	r := httptest.NewRequest("GET", "http://"+lanHost+path, nil)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: lanCookie, Value: cookie})
	}
	return r
}

func lanWrite(path, body string) *http.Request {
	r := httptest.NewRequest("POST", "http://"+lanHost+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: lanCookie, Value: lanToken})
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(TokenHeader, token)
	r.Header.Set("Origin", "http://"+lanHost)
	return r
}

func wantNothing(t *testing.T, name string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusNotFound || w.Body.Len() != 0 || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("%s: status %d, body %q, cookie %q; want an empty 404", name, w.Code, w.Body, w.Header().Get("Set-Cookie"))
	}
}

func TestLANOpensWithTheToken(t *testing.T) {
	f := newLANFixture(t)
	w := f.lan(lanGet("/?t="+lanToken, ""))
	wantCode(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `<meta name="atask-token" content="`+token+`">`) {
		t.Fatalf("no page:\n%s", w.Body)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies %v", cookies)
	}
	c := cookies[0]
	if c.Name != lanCookie || c.Value != lanToken || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" ||
		c.MaxAge != 0 || !c.Expires.IsZero() {
		t.Fatalf("cookie %+v", c)
	}
	if f.srv.LANCookie() != lanCookie {
		t.Fatalf("LANCookie %q", f.srv.LANCookie())
	}
	for _, path := range []string{"/", "/api/items", "/api/items/2", "/api/meta", "/api/version", "/static/app.js"} {
		w := f.lan(lanGet(path, lanToken))
		wantCode(t, w, http.StatusOK)
		if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") ||
			w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: headers %v", path, w.Header())
		}
	}
	wantCode(t, f.lan(lanGet("/nope", lanToken)), http.StatusNotFound)
}

func lanCookieSecure(t *testing.T, f *fixture, r *http.Request) bool {
	t.Helper()
	w := f.lan(r)
	wantCode(t, w, http.StatusOK)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies %v", cookies)
	}
	return cookies[0].Secure
}

func TestLANCookieSecureOnlyOverTLS(t *testing.T) {
	f := newLANFixture(t)

	if lanCookieSecure(t, f, lanGet("/?t="+lanToken, "")) {
		t.Error("plain HTTP: cookie is Secure; the browser would not send it back over http")
	}

	r := lanGet("/?t="+lanToken, "")
	r.TLS = &tls.ConnectionState{}
	if !lanCookieSecure(t, f, r) {
		t.Error("HTTPS: cookie is not Secure")
	}

	r = lanGet("/?t="+lanToken, "")
	r.Header.Set("X-Forwarded-Proto", "https")
	if lanCookieSecure(t, f, r) {
		t.Error("X-Forwarded-Proto is believed; any client on the network can send it")
	}
}

func TestLANWrites(t *testing.T) {
	f := newLANFixture(t)
	wantCode(t, f.lan(lanWrite("/api/items/1/comment", `{"body":"from the phone"}`)), http.StatusOK)
	wantCode(t, f.lan(lanWrite("/api/items/1/priority", `{"priority":5}`)), http.StatusOK)
	wantCode(t, f.lan(lanWrite("/api/items/2/status", `{"status":"review"}`)), http.StatusOK)
	wantCode(t, f.lan(lanWrite("/api/items/1/done", `{"note":"done on the phone"}`)), http.StatusOK)
	if it := f.item(1); it.Status != "done" || it.Priority != 5 {
		t.Fatalf("%+v", it)
	}
	if it := f.item(2); it.Status != "review" {
		t.Fatalf("%+v", it)
	}
	if c, _ := f.st.Comments(context.Background(), 1); len(c) != 2 || c[0].Body != "from the phone" || c[0].Author != "lead" {
		t.Fatalf("%+v", c)
	}
}

func TestLANRefusesWithoutTheToken(t *testing.T) {
	f := newLANFixture(t)
	for _, path := range []string{"/", "/api/items", "/api/items/1", "/api/meta", "/api/version",
		"/api/thread?name=a", "/api/activity?day=2026-12-10", "/api/matrix?group=repo", "/static/app.js", "/nope"} {
		wantNothing(t, "no cookie "+path, f.lan(lanGet(path, "")))
		wantNothing(t, "wrong cookie "+path, f.lan(lanGet(path, "guess")))
		wantNothing(t, "write token as cookie "+path, f.lan(lanGet(path, token)))
		r := lanGet(path, "")
		r.Header.Set("Cookie", lanCookie+"=")
		wantNothing(t, "empty cookie "+path, f.lan(r))
		r = lanGet(path, "")
		r.Header.Set(TokenHeader, token)
		wantNothing(t, "write token in the header "+path, f.lan(r))
	}
	for _, q := range []string{"/?t=", "/?t=guess", "/?t=" + token, "/?t=" + lanToken[:len(lanToken)-1], "/?t=" + lanToken + "x",
		"/api/items?t=" + lanToken, "/static/app.js?t=" + lanToken} {
		wantNothing(t, q, f.lan(lanGet(q, "")))
	}
	for _, change := range []func(r *http.Request){
		func(r *http.Request) { r.Header.Del("Cookie") },
		func(r *http.Request) { r.Header.Set("Cookie", lanCookie+"=guess") },
		func(r *http.Request) { r.Header.Del("Cookie"); r.URL.RawQuery = "t=" + lanToken },
	} {
		r := lanWrite("/api/items/1/done", `{}`)
		change(r)
		wantNothing(t, "write "+r.Header.Get("Cookie")+r.URL.RawQuery, f.lan(r))
	}
	for _, h := range []string{"evil.example", "evil.example:7362", "192.168.1.5", "192.168.1.5:9999", "192.168.1.6:7362", host, "localhost:7362", ""} {
		for _, path := range []string{"/", "/api/items", "/?t=" + lanToken} {
			r := lanGet(path, lanToken)
			r.Host = h
			wantNothing(t, "host "+h+" "+path, f.lan(r))
		}
		r := lanWrite("/api/items/1/done", `{}`)
		r.Host = h
		r.Header.Set("Origin", "http://"+h)
		wantNothing(t, "write host "+h, f.lan(r))
	}
	wantCode(t, f.do(httptest.NewRequest("GET", "http://"+lanHost+"/api/items", nil)), http.StatusMisdirectedRequest)
	if it := f.item(1); it.Status != "open" || f.backups != 0 {
		t.Fatalf("something was written: %+v, backups %d", it, f.backups)
	}
}

func TestLANRefusesCrossSiteWrites(t *testing.T) {
	f := newLANFixture(t)
	cases := map[string]func(r *http.Request){
		"no write token":           func(r *http.Request) { r.Header.Del(TokenHeader) },
		"wrong write token":        func(r *http.Request) { r.Header.Set(TokenHeader, "guess") },
		"LAN token as write token": func(r *http.Request) { r.Header.Set(TokenHeader, lanToken) },
		"other site":               func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		"other machine on LAN":     func(r *http.Request) { r.Header.Set("Origin", "http://192.168.1.6:7362") },
		"other port":               func(r *http.Request) { r.Header.Set("Origin", "http://192.168.1.5:8080") },
		"the local page's origin":  func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:7362") },
		"null origin":              func(r *http.Request) { r.Header.Set("Origin", "null") },
		"cross-site fetch":         func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"same-site fetch":          func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
		"form post":                func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") },
	}
	for name, change := range cases {
		r := lanWrite("/api/items/1/done", `{"note":"x"}`)
		change(r)
		w := f.lan(r)
		want := http.StatusForbidden
		if name == "form post" {
			want = http.StatusUnsupportedMediaType
		}
		if w.Code != want {
			t.Errorf("%s: status %d, want %d: %s", name, w.Code, want, w.Body)
		}
	}
	if it := f.item(1); it.Status != "open" || f.backups != 0 {
		t.Fatalf("something was written: %+v, backups %d", it, f.backups)
	}
	if c, _ := f.st.Comments(context.Background(), 1); len(c) != 0 {
		t.Fatalf("comments written: %v", c)
	}
}

func TestLANOff(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "atask.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv, err := New(context.Background(), Options{Store: st, Hosts: []string{host}, Token: token})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	for _, r := range []*http.Request{lanGet("/?t=", ""), lanGet("/api/items", "x")} {
		w := httptest.NewRecorder()
		srv.LAN().ServeHTTP(w, r)
		wantNothing(t, r.URL.String(), w)
	}
	for _, opt := range []Options{
		{Store: st, Hosts: []string{host}, Token: token, LANHosts: []string{lanHost}},
		{Store: st, Hosts: []string{host}, Token: token, LANHosts: []string{lanHost}, LANToken: token},
		{Store: st, Hosts: []string{host}, Token: token, LANHosts: []string{"no-port"}, LANToken: lanToken},
	} {
		if _, err := New(context.Background(), opt); err == nil {
			t.Errorf("no error for %+v", opt)
		}
	}
}
