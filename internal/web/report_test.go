package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestReport: the page adds to the report (never replaces it), shows it on
// one item and leaves it out of the list; what could not go outside is
// refused with the reason and nothing is written.
func TestReport(t *testing.T) {
	f := newFixture(t, "lead")
	wantCode(t, f.post("/api/items/1/report", `{"body":"Added the form: https://github.com/example/web/pull/19"}`), http.StatusOK)
	wantCode(t, f.post("/api/items/1/report", `{"body":"Checked on a phone."}`), http.StatusOK)
	want := "Added the form: https://github.com/example/web/pull/19\n\nChecked on a phone."
	if got := f.item(1).Report; got != want {
		t.Fatalf("report = %q, want %q", got, want)
	}

	show := decodeJSON[map[string]any](t, f.get("/api/items/1"))
	if show["report"] != want {
		t.Fatalf("show: report = %v", show["report"])
	}
	if strings.Contains(f.get("/api/items").Body.String(), "Checked on a phone") {
		t.Fatal("the list carries the report")
	}

	w := f.post("/api/items/1/report", `{"body":"PR #19 and atask-3"}`)
	wantCode(t, w, http.StatusBadRequest)
	r := decodeJSON[map[string]string](t, w)
	if !strings.Contains(r["error"], `"#19"`) || !strings.Contains(r["error"], `"atask-3"`) || !strings.Contains(r["hint"], "comment") {
		t.Fatalf("refusal: %v", r)
	}
	if got := f.item(1).Report; got != want {
		t.Fatalf("written after a refusal: %q", got)
	}
	wantCode(t, f.post("/api/items/1/report", `{"body":"   "}`), http.StatusBadRequest)
	wantCode(t, f.post("/api/items/1/report", `{"body":"x","replace":true}`), http.StatusBadRequest)
	wantCode(t, f.post("/api/items/99/report", `{"body":"x"}`), http.StatusNotFound)
}

func TestReportFollowsThePolicy(t *testing.T) {
	// a guarded role adds to an item with a guard label
	f := newFixture(t, "worker")
	wantCode(t, f.post("/api/items/4/report", `{"body":"Looked at it."}`), http.StatusOK)
	if got := f.item(4).Report; got != "Looked at it." {
		t.Fatalf("report = %q", got)
	}
	f = newFixture(t, "guest")
	wantCode(t, f.post("/api/items/1/report", `{"body":"x"}`), http.StatusForbidden)
}
