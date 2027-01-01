package item

import (
	"reflect"
	"testing"

	"github.com/kmk2t/atask/internal/store"
)

func TestParseLink(t *testing.T) {
	good := map[string]store.Link{
		"https://example.com/pull/5":              {URL: "https://example.com/pull/5"},
		"http://127.0.0.1:8080/x?a=1,2#top":       {URL: "http://127.0.0.1:8080/x?a=1,2#top"},
		"  https://example.com/a   PR 5, merged ": {URL: "https://example.com/a", Name: "PR 5, merged"},
		"HTTPS://example.com/資料 設計の資料":            {URL: "HTTPS://example.com/資料", Name: "設計の資料"},
	}
	for in, want := range good {
		if got, err := ParseLink(in); err != nil || got != want {
			t.Errorf("ParseLink(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", " ", "example.com", "/pull/5", "//example.com/x", "PR https://example.com/", "#5",
		"javascript:alert(1)", "JavaScript://example.com/%0aalert(1)", "data:text/html,x", "file:///etc/hosts",
		"ftp://example.com/", "mailto:a@example.com", "https:", "https://", "https:///path", "https://:443/", "https:example.com",
		"https://" + "user:secret" + "@example.com/", "https://" + "user" + "@example.com/",
		"https://example.com/ two\nlines", "https://example.com/ a\tb", "https://example.com/\x00",
	} {
		if got, err := ParseLink(in); err == nil {
			t.Errorf("ParseLink(%q) = %+v, want an error", in, got)
		}
	}
	for _, l := range []store.Link{{URL: "https://example.com/a b"}, {URL: "https://example.com/\nhttps://x.example/"}, {URL: " https://example.com/"}} {
		if got, err := cleanLink(l); err == nil {
			t.Errorf("cleanLink(%+v) = %+v, want an error", l, got)
		}
	}
}

func TestChangeLinks(t *testing.T) {
	a, b, c := store.Link{URL: "https://a.example/", Name: "a"}, store.Link{URL: "https://b.example/"}, store.Link{URL: "https://c.example/"}
	have := []store.Link{a, b}
	cases := []struct {
		add    []store.Link
		remove []string
		want   []store.Link
	}{
		{nil, nil, have},
		{[]store.Link{c, c}, nil, []store.Link{a, b, c}},
		{[]store.Link{{URL: a.URL}}, nil, have},
		{[]store.Link{{URL: a.URL, Name: "new"}}, nil, []store.Link{{URL: a.URL, Name: "new"}, b}},
		{nil, []string{a.URL, "https://nope.example/"}, []store.Link{b}},
		{[]store.Link{c}, []string{c.URL}, have},
		{nil, []string{a.URL, b.URL}, []store.Link{}},
	}
	for _, tc := range cases {
		if got := changeLinks(have, tc.add, tc.remove); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("changeLinks(+%v, -%v) = %v, want %v", tc.add, tc.remove, got, tc.want)
		}
	}
	if have[0] != a || have[1] != b {
		t.Fatalf("changeLinks changed its input: %v", have)
	}
}

func TestCheckDue(t *testing.T) {
	for _, d := range []string{"", "2027-01-10", "2028-02-29"} {
		if err := checkDue(d); err != nil {
			t.Errorf("checkDue(%q) = %v", d, err)
		}
	}
	for _, d := range []string{"2027-02-29", "2027-1-5", "2027/01/10", "01-10", "tomorrow", "2027-01-10T09:00", " 2027-01-10", "2027-01-10\n"} {
		if err := checkDue(d); err == nil {
			t.Errorf("checkDue(%q) passed", d)
		}
	}
}
