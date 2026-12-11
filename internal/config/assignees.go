package config

import (
	"fmt"
	"strings"
)

// Assignees says which assignee names are people. An item's assignee is whose
// turn it is; an item assigned to a person waits for that person's hands or
// answer. Every other assignee is an agent, and an item without one is
// nobody's turn yet.
type Assignees struct {
	People []string `toml:"people" json:"people"`
}

// Kinds of assignee (Config.Who).
const (
	WhoPeople = "people"
	WhoAgents = "agents"
	WhoNobody = "nobody"
)

// WhoKinds lists the kinds of assignee in the order they are shown.
var WhoKinds = []string{WhoPeople, WhoAgents, WhoNobody}

// IsPerson reports whether the assignee is one of [assignees] people.
func (c Config) IsPerson(assignee string) bool {
	return assignee != "" && contains(c.Assignees.People, assignee)
}

// Who is the kind of the assignee: people, agents or nobody (no assignee).
func (c Config) Who(assignee string) string {
	switch {
	case assignee == "":
		return WhoNobody
	case c.IsPerson(assignee):
		return WhoPeople
	}
	return WhoAgents
}

func parseAssignees(raw *Assignees, cfg *Config) error {
	if raw == nil || raw.People == nil {
		return nil
	}
	cfg.Assignees.People = []string{}
	for _, p := range raw.People {
		if strings.TrimSpace(p) == "" || strings.ContainsAny(p, "\t\r\n") {
			return fmt.Errorf("assignees.people: %q: a name must be one line, without tabs, and not empty", p)
		}
		if !contains(cfg.Assignees.People, p) {
			cfg.Assignees.People = append(cfg.Assignees.People, p)
		}
	}
	return nil
}

func (c Config) encodeAssignees(b *strings.Builder) {
	if len(c.Assignees.People) == 0 {
		return
	}
	q := make([]string, len(c.Assignees.People))
	for i, p := range c.Assignees.People {
		q[i] = quote(p)
	}
	fmt.Fprintf(b, "\n[assignees]\npeople = [%s]\n", strings.Join(q, ", "))
}
