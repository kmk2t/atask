package config

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Assignees is [assignees]: the assignee names that may be used, each with
// whether it is a person or an agent and what it is for. Fixed names come
// from [assignees.names]; shapes ([[assignees.shapes]]) allow names made of
// parts, such as one session per repository and task. Without [assignees]
// (Config.Assignees is nil) any name may be used and every assignee counts as
// an agent.
//
// An item's assignee is whoever has the turn now; an item that just sits there
// has no assignee.
type Assignees struct {
	// HowToAdd is the last part of the hint when a name is refused: how
	// names are added where this config is used.
	HowToAdd string          `json:"how_to_add"`
	Names    []AssigneeName  `json:"names"`
	Shapes   []AssigneeShape `json:"shapes"`
}

// Kinds of assignee.
const (
	KindPerson = "person"
	KindAgent  = "agent"
)

type AssigneeName struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Desc string `json:"desc"`
}

// AssigneeShape allows every name made of its fixed text and {parts}; a part
// is one or more characters other than "/" and white space
// ("worker:{repo}/{task}").
type AssigneeShape struct {
	Shape string `json:"shape"`
	Kind  string `json:"kind"`
	Desc  string `json:"desc"`

	re *regexp.Regexp
}

// Match reports whether name has the shape.
func (s AssigneeShape) Match(name string) bool { return s.re != nil && s.re.MatchString(name) }

// Values of `atask ls --who`.
const (
	WhoPeople = "people"
	WhoAgents = "agents"
	WhoNobody = "nobody"
)

// WhoValues lists the values of `atask ls --who`.
var WhoValues = []string{WhoPeople, WhoAgents, WhoNobody}

// AssigneeInfo is what the config says about one assignee name.
type AssigneeInfo struct {
	Name    string `json:"name"`
	Allowed bool   `json:"allowed"`
	Kind    string `json:"kind"`            // person or agent ("" for no assignee)
	Desc    string `json:"desc,omitempty"`  // of the name, or of the shape it has
	Shape   string `json:"shape,omitempty"` // the shape it has, when it is not a fixed name
}

// JudgeAssignee says whether name may be used as an assignee and what it is.
// A fixed name comes before the shapes. No assignee ("") is always allowed;
// without [assignees] every name is allowed and is an agent.
func (c Config) JudgeAssignee(name string) AssigneeInfo {
	if name == "" {
		return AssigneeInfo{Allowed: true}
	}
	a := c.Assignees
	if a == nil {
		return AssigneeInfo{Name: name, Allowed: true, Kind: KindAgent}
	}
	for _, n := range a.Names {
		if n.Name == name {
			return AssigneeInfo{Name: name, Allowed: true, Kind: n.Kind, Desc: n.Desc}
		}
	}
	for _, s := range a.Shapes {
		if s.Match(name) {
			return AssigneeInfo{Name: name, Allowed: true, Kind: s.Kind, Desc: s.Desc, Shape: s.Shape}
		}
	}
	return AssigneeInfo{Name: name, Kind: KindAgent}
}

// IsPerson reports whether the assignee is a person: a name or shape of
// [assignees] with kind = "person".
func (c Config) IsPerson(assignee string) bool {
	return assignee != "" && c.JudgeAssignee(assignee).Kind == KindPerson
}

// IsCoordinator reports whether the assignee is an agent that hands out and
// answers rather than does the work. It is a fixed name of [assignees] of kind
// agent: the ones [post] sends reports to, or, when [post] names none, every
// one as long as agents that do the work have shapes (one name per session).
// No name is known to atask itself: without [assignees], nobody is a
// coordinator.
func (c Config) IsCoordinator(assignee string) bool {
	if !c.isFixedAgent(assignee) {
		return false
	}
	posted := false
	for _, p := range c.Post {
		if p.Assignee == assignee {
			return true
		}
		posted = posted || c.isFixedAgent(p.Assignee)
	}
	if posted {
		return false
	}
	for _, s := range c.Assignees.Shapes {
		if s.Kind == KindAgent {
			return true
		}
	}
	return false
}

func (c Config) isFixedAgent(assignee string) bool {
	if c.Assignees == nil || assignee == "" {
		return false
	}
	info := c.JudgeAssignee(assignee)
	return info.Allowed && info.Kind == KindAgent && info.Shape == ""
}

// Who is the value of `atask ls --who` that the assignee falls under.
func (c Config) Who(assignee string) string {
	switch {
	case assignee == "":
		return WhoNobody
	case c.IsPerson(assignee):
		return WhoPeople
	}
	return WhoAgents
}

// People lists the fixed names, then the shapes, of kind person, in file order.
func (c Config) People() []string {
	out := []string{}
	if c.Assignees == nil {
		return out
	}
	for _, n := range c.Assignees.Names {
		if n.Kind == KindPerson {
			out = append(out, n.Name)
		}
	}
	for _, s := range c.Assignees.Shapes {
		if s.Kind == KindPerson {
			out = append(out, s.Shape)
		}
	}
	return out
}

// PersonRank orders the people as [assignees] lists them: the index of the
// fixed name or the shape the assignee has among People, or -1 for anyone
// who is not a person.
func (c Config) PersonRank(assignee string) int {
	info := c.JudgeAssignee(assignee)
	if info.Kind != KindPerson {
		return -1
	}
	key := info.Shape
	if key == "" {
		key = assignee
	}
	for i, p := range c.People() {
		if p == key {
			return i
		}
	}
	return -1
}

// AllowedNames lists the fixed names and the shapes, as the hint of a refused
// name shows them.
func (a *Assignees) AllowedNames() []string {
	if a == nil {
		return nil
	}
	out := make([]string, 0, len(a.Names)+len(a.Shapes))
	for _, n := range a.Names {
		out = append(out, n.Name)
	}
	for _, s := range a.Shapes {
		out = append(out, s.Shape)
	}
	return out
}

// CheckAssigneeName is what a name in [assignees] must be: one line, without
// tabs, not empty and without white space at either end.
func CheckAssigneeName(name string) error {
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name, "\t\r\n") {
		return fmt.Errorf("%q: an assignee name is one line without tabs, not empty and without spaces at either end", name)
	}
	return nil
}

var (
	shapePart = regexp.MustCompile(`\{([A-Za-z0-9_-]+)\}`)
	shapeText = `[^/\s]+`
)

func compileShape(shape string) (*regexp.Regexp, error) {
	if err := CheckAssigneeName(shape); err != nil {
		return nil, err
	}
	if strings.ContainsAny(shapePart.ReplaceAllString(shape, ""), "{}") {
		return nil, fmt.Errorf("%q: write a part as {name} (letters, digits, _ and -)", shape)
	}
	var b strings.Builder
	b.WriteString("^")
	last := 0
	for _, m := range shapePart.FindAllStringIndex(shape, -1) {
		b.WriteString(regexp.QuoteMeta(shape[last:m[0]]))
		b.WriteString(shapeText)
		last = m[1]
	}
	b.WriteString(regexp.QuoteMeta(shape[last:]))
	b.WriteString("$")
	return regexp.Compile(b.String())
}

type rawAssignees struct {
	HowToAdd *string `toml:"how_to_add"`
	Names    map[string]struct {
		Kind *string `toml:"kind"`
		Desc *string `toml:"desc"`
	} `toml:"names"`
	Shapes []struct {
		Shape *string `toml:"shape"`
		Kind  *string `toml:"kind"`
		Desc  *string `toml:"desc"`
	} `toml:"shapes"`
}

func assigneeKind(where string, v *string) (string, error) {
	if v == nil {
		return KindAgent, nil
	}
	if *v != KindPerson && *v != KindAgent {
		return "", fmt.Errorf("%s: kind must be %q or %q (got %q)", where, KindPerson, KindAgent, *v)
	}
	return *v, nil
}

func parseAssignees(md toml.MetaData, raw *rawAssignees, cfg *Config) error {
	if !md.IsDefined("assignees") {
		return nil
	}
	if raw == nil {
		raw = &rawAssignees{}
	}
	a := &Assignees{Names: []AssigneeName{}, Shapes: []AssigneeShape{}}
	var err error
	if a.HowToAdd, err = oneLine("assignees.how_to_add", raw.HowToAdd, false); err != nil {
		return err
	}
	for _, k := range md.Keys() {
		if len(k) != 3 || k[0] != "assignees" || k[1] != "names" {
			continue
		}
		name := k[2]
		if err := CheckAssigneeName(name); err != nil {
			return fmt.Errorf("assignees.names: %w", err)
		}
		where := "assignees.names." + key(name)
		r := raw.Names[name]
		n := AssigneeName{Name: name}
		if n.Kind, err = assigneeKind(where, r.Kind); err != nil {
			return err
		}
		if n.Desc, err = oneLine(where+": desc (what the name is for)", r.Desc, true); err != nil {
			return err
		}
		a.Names = append(a.Names, n)
	}
	for i, r := range raw.Shapes {
		where := fmt.Sprintf("assignees.shapes[%d]", i)
		s := AssigneeShape{}
		if s.Shape, err = oneLine(where+": shape", r.Shape, true); err != nil {
			return err
		}
		if s.re, err = compileShape(s.Shape); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		for _, prev := range a.Shapes {
			if prev.Shape == s.Shape {
				return fmt.Errorf("%s: the shape %q is written twice", where, s.Shape)
			}
		}
		if s.Kind, err = assigneeKind(where, r.Kind); err != nil {
			return err
		}
		if s.Desc, err = oneLine(where+": desc (what the names of the shape are for)", r.Desc, true); err != nil {
			return err
		}
		a.Shapes = append(a.Shapes, s)
	}
	if len(a.Names)+len(a.Shapes) == 0 {
		return fmt.Errorf("assignees: write [assignees.names] or [[assignees.shapes]] (with neither, no name could be used); remove [assignees] to allow any name")
	}
	cfg.Assignees = a
	return nil
}

// checkAssignees runs after [post] is read: a preset may only name an
// assignee that [assignees] allows.
func (c Config) checkAssignees() error {
	for _, p := range c.Post {
		if p.Assignee != "" && !c.JudgeAssignee(p.Assignee).Allowed {
			return fmt.Errorf("post.%s: assignee %q is not allowed by [assignees] (allowed: %s)",
				p.Name, p.Assignee, strings.Join(c.Assignees.AllowedNames(), ", "))
		}
	}
	return nil
}

func (c Config) encodeAssignees(b *strings.Builder) {
	a := c.Assignees
	if a == nil {
		return
	}
	b.WriteString("\n[assignees]\n")
	if a.HowToAdd != "" {
		fmt.Fprintf(b, "how_to_add = %s\n", quote(a.HowToAdd))
	}
	if len(a.Names) > 0 {
		b.WriteString("\n[assignees.names]\n")
		for _, n := range a.Names {
			fmt.Fprintf(b, "%s = { kind = %s, desc = %s }\n", key(n.Name), quote(n.Kind), quote(n.Desc))
		}
	}
	for _, s := range a.Shapes {
		fmt.Fprintf(b, "\n[[assignees.shapes]]\nshape = %s\nkind = %s\ndesc = %s\n", quote(s.Shape), quote(s.Kind), quote(s.Desc))
	}
}
