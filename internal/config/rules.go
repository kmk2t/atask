package config

import (
	"fmt"
	"regexp"
	"strings"
)

var placeholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// checkTemplate makes sure every {name} in the template is a named group.
func checkTemplate(re *regexp.Regexp, tmpl string) error {
	names := map[string]bool{}
	for _, n := range re.SubexpNames() {
		if n != "" {
			names[n] = true
		}
	}
	for _, m := range placeholder.FindAllStringSubmatch(tmpl, -1) {
		if !names[m[1]] {
			return fmt.Errorf("template refers to {%s}, which is not a named group in the pattern", m[1])
		}
	}
	return nil
}

// Apply matches path against the rule and expands the template.
func (r ThreadRule) Apply(path string) (string, bool) {
	if r.re == nil {
		return "", false
	}
	m := r.re.FindStringSubmatch(path)
	if m == nil {
		return "", false
	}
	out := placeholder.ReplaceAllStringFunc(r.Template, func(s string) string {
		name := s[1 : len(s)-1]
		return m[r.re.SubexpIndex(name)]
	})
	return out, out != ""
}

// TildePath writes path with the home directory as "~" so that rules and
// stored paths do not contain a user name.
func TildePath(path, home string) string {
	if home == "" {
		return path
	}
	home = strings.TrimRight(home, "/")
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+"/") {
		return "~" + path[len(home):]
	}
	return path
}
