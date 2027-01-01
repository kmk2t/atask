package item

import (
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

const linkHint = "give an http or https address, then a name if you like: 'https://example.com/pull/5 PR 5'"

// ParseLink reads "<url>" or "<url> <name>".
func ParseLink(s string) (store.Link, error) {
	s = strings.TrimSpace(s)
	l := store.Link{URL: s}
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		l.URL, l.Name = s[:i], s[i:]
	}
	return cleanLink(l)
}

// cleanLink trims the name and checks the link. Only http and https pass: a
// page may show a link as it is, and javascript: would run there.
func cleanLink(l store.Link) (store.Link, error) {
	l.Name = strings.TrimSpace(l.Name)
	if strings.ContainsFunc(l.Name, unicode.IsControl) {
		return l, errs.New(errs.Usage, linkHint, "the name of a link must be a single line without tabs")
	}
	u, err := url.Parse(l.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		strings.ContainsFunc(l.URL, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return l, errs.New(errs.Usage, linkHint, "link %q is not an http or https URL", l.URL)
	}
	if u.User != nil {
		return l, errs.New(errs.Usage, "take out the part before the @", "a link must not carry a user name or a password")
	}
	return l, nil
}

func cleanLinks(links []store.Link) ([]store.Link, error) {
	out := make([]store.Link, 0, len(links))
	for _, l := range links {
		l, err := cleanLink(l)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func changeLinks(links, add []store.Link, remove []string) []store.Link {
	out := append([]store.Link{}, links...)
	for _, l := range add {
		i := slices.IndexFunc(out, func(have store.Link) bool { return have.URL == l.URL })
		switch {
		case i < 0:
			out = append(out, l)
		case l.Name != "":
			out[i].Name = l.Name
		}
	}
	return slices.DeleteFunc(out, func(l store.Link) bool { return slices.Contains(remove, l.URL) })
}

func checkDue(d string) error {
	if d == "" || ValidDay(d) {
		return nil
	}
	return errs.New(errs.Usage, `write the day as yyyy-MM-dd; "" takes it off`, "bad due date %q", d)
}
