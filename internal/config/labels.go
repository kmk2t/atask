package config

import (
	"fmt"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// Labels is [labels]: the labels that may be put on items, each with a
// description. Without [labels] (Config.Labels is nil) any label may be used.
type Labels struct {
	// HowToAdd is the last part of the hint when a label is refused: how
	// labels are added where this config is used.
	HowToAdd string       `json:"how_to_add"`
	Names    []LabelName  `json:"names"`
	Groups   []LabelGroup `json:"groups"`
	Deny     []LabelDeny  `json:"deny"`
}

type LabelName struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
	By   string `json:"by,omitempty"`
}

// LabelGroup is a kind of label whose names are registered in the database
// (atask labels add <group> <name> -d <desc>) by the roles in Register.
type LabelGroup struct {
	Name     string   `json:"name"`
	Desc     string   `json:"desc"`
	By       string   `json:"by,omitempty"`
	Register []string `json:"register"`
}

// LabelDeny is a label that is refused, with what to do instead.
type LabelDeny struct {
	Name string `json:"name"`
	Hint string `json:"hint"`
}

// Registered is a label registered in a group (the database's label_names).
type Registered struct {
	Group string
	Desc  string
}

type LabelKind string

const (
	LabelNames      LabelKind = "names"
	LabelGroupKind  LabelKind = "group"
	LabelPost       LabelKind = "post"
	LabelGuard      LabelKind = "guard"
	LabelKeep       LabelKind = "keep"
	LabelDenied     LabelKind = "deny"
	LabelNotAllowed LabelKind = "not allowed"
	// LabelAny is every other label when there is no [labels].
	LabelAny LabelKind = "any"
)

var labelKindOrder = []LabelKind{LabelNames, LabelGroupKind, LabelPost, LabelGuard, LabelKeep, LabelAny, LabelDenied, LabelNotAllowed}

func (k LabelKind) Rank() int {
	for i, v := range labelKindOrder {
		if v == k {
			return i
		}
	}
	return len(labelKindOrder)
}

type LabelInfo struct {
	Name  string    `json:"name"`
	Kind  LabelKind `json:"kind"`
	Group string    `json:"group,omitempty"`
	Desc  string    `json:"desc"`
	By    string    `json:"by,omitempty"`
	// Hint is the deny value, or why a registered name is not allowed.
	Hint string `json:"hint,omitempty"`
}

func (l LabelInfo) Allowed() bool { return l.Kind != LabelDenied && l.Kind != LabelNotAllowed }

// Verdict is the kind as `atask labels` prints it: group:<name> for a group.
func (l LabelInfo) Verdict() string {
	if l.Kind == LabelGroupKind {
		return "group:" + l.Group
	}
	return string(l.Kind)
}

const (
	descPost  = "an item made by atask post %s"
	descGuard = "guard label (policy.guard_labels): guarded roles may only comment on the item or set it to review"
	descKeep  = "atask keep-open: the thread's session should stay open"
)

func (l *Labels) Group(name string) (LabelGroup, bool) {
	if l != nil {
		for _, g := range l.Groups {
			if g.Name == name {
				return g, true
			}
		}
	}
	return LabelGroup{}, false
}

func (l *Labels) name(n string) (LabelName, bool) {
	if l != nil {
		for _, v := range l.Names {
			if v.Name == n {
				return v, true
			}
		}
	}
	return LabelName{}, false
}

func (l *Labels) deny(n string) (LabelDeny, bool) {
	if l != nil {
		for _, v := range l.Deny {
			if v.Name == n {
				return v, true
			}
		}
	}
	return LabelDeny{}, false
}

// GroupNames lists the groups in file order.
func (l *Labels) GroupNames() []string {
	if l == nil {
		return nil
	}
	out := make([]string, len(l.Groups))
	for i, g := range l.Groups {
		out[i] = g.Name
	}
	return out
}

func (c Config) builtinLabel(name string) (LabelKind, string, bool) {
	switch {
	case contains(c.PresetNames(), name):
		return LabelPost, fmt.Sprintf(descPost, name), true
	case contains(c.Policy.GuardLabels, name):
		return LabelGuard, descGuard, true
	case name == KeepLabel:
		return LabelKeep, descKeep, true
	}
	return "", "", false
}

// JudgeLabel says whether name may be put on an item and why, given the
// names registered in groups (the database's label_names). Deny comes first;
// the [post] names, the guard labels and keep are always allowed (a
// [labels.names] entry only gives them its description).
func (c Config) JudgeLabel(name string, reg map[string]Registered) LabelInfo {
	info := LabelInfo{Name: name}
	if d, ok := c.Labels.deny(name); ok {
		info.Kind, info.Hint = LabelDenied, d.Hint
		return info
	}
	n, listed := c.Labels.name(name)
	if kind, desc, ok := c.builtinLabel(name); ok {
		info.Kind, info.Desc = kind, desc
		if listed {
			info.Desc, info.By = n.Desc, n.By
		}
		return info
	}
	if listed {
		info.Kind, info.Desc, info.By = LabelNames, n.Desc, n.By
		return info
	}
	if r, ok := reg[name]; ok {
		info.Group, info.Desc = r.Group, r.Desc
		g, ok := c.Labels.Group(r.Group)
		switch {
		case c.Labels == nil:
			info.Kind = LabelAny
		case ok:
			info.Kind, info.By = LabelGroupKind, g.By
		default:
			info.Kind = LabelNotAllowed
			info.Hint = fmt.Sprintf("registered in the group %q, which [labels.groups] no longer has", r.Group)
		}
		return info
	}
	if c.Labels == nil {
		info.Kind = LabelAny
		return info
	}
	info.Kind = LabelNotAllowed
	return info
}

// KnownLabels lists every label the config (and the registered names) gives
// a meaning: [labels.names], the registered names, the [post] names, the guard
// labels, keep and [labels.deny], each judged.
func (c Config) KnownLabels(reg map[string]Registered) []LabelInfo {
	seen := map[string]bool{}
	var out []LabelInfo
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, c.JudgeLabel(name, reg))
		}
	}
	if c.Labels != nil {
		for _, n := range c.Labels.Names {
			add(n.Name)
		}
	}
	names := make([]string, 0, len(reg))
	for n := range reg {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		add(n)
	}
	for _, n := range c.PresetNames() {
		add(n)
	}
	for _, n := range c.Policy.GuardLabels {
		add(n)
	}
	add(KeepLabel)
	if c.Labels != nil {
		for _, d := range c.Labels.Deny {
			add(d.Name)
		}
	}
	return out
}

// AllLabels is KnownLabels followed by the other labels in use, judged and
// sorted by name.
func (c Config) AllLabels(reg map[string]Registered, inUse []string) []LabelInfo {
	out := c.KnownLabels(reg)
	known := make(map[string]bool, len(out))
	for _, in := range out {
		known[in.Name] = true
	}
	rest := []string{}
	for _, l := range inUse {
		if !known[l] {
			known[l] = true
			rest = append(rest, l)
		}
	}
	sort.Strings(rest)
	for _, l := range rest {
		out = append(out, c.JudgeLabel(l, reg))
	}
	return out
}

type rawLabels struct {
	HowToAdd *string `toml:"how_to_add"`
	Names    map[string]struct {
		Desc *string `toml:"desc"`
		By   *string `toml:"by"`
	} `toml:"names"`
	Groups []struct {
		Name     *string  `toml:"name"`
		Desc     *string  `toml:"desc"`
		By       *string  `toml:"by"`
		Register []string `toml:"register"`
	} `toml:"groups"`
	Deny map[string]string `toml:"deny"`
}

func oneLine(where string, v *string, required bool) (string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		if required {
			return "", fmt.Errorf("%s is required", where)
		}
		return "", nil
	}
	if strings.ContainsAny(*v, "\r\n") {
		return "", fmt.Errorf("%s must be a single line", where)
	}
	return strings.TrimSpace(*v), nil
}

func parseLabels(md toml.MetaData, raw *rawLabels, cfg *Config) error {
	if !md.IsDefined("labels") {
		return nil
	}
	l := &Labels{Names: []LabelName{}, Groups: []LabelGroup{}, Deny: []LabelDeny{}}
	if raw == nil {
		raw = &rawLabels{}
	}
	var err error
	if l.HowToAdd, err = oneLine("labels.how_to_add", raw.HowToAdd, false); err != nil {
		return err
	}
	for _, key := range md.Keys() {
		if len(key) != 3 || key[0] != "labels" {
			continue
		}
		name := key[2]
		switch key[1] {
		case "names":
			if err := CheckLabel(name); err != nil {
				return fmt.Errorf("labels.names: %w", err)
			}
			r := raw.Names[name]
			n := LabelName{Name: name}
			if n.Desc, err = oneLine("labels.names."+key[2]+": desc (what the label is for)", r.Desc, true); err != nil {
				return err
			}
			if n.By, err = oneLine("labels.names."+key[2]+": by", r.By, false); err != nil {
				return err
			}
			l.Names = append(l.Names, n)
		case "deny":
			if err := CheckLabel(name); err != nil {
				return fmt.Errorf("labels.deny: %w", err)
			}
			hint := raw.Deny[name]
			if strings.ContainsAny(hint, "\r\n") {
				return fmt.Errorf("labels.deny.%s: the hint must be a single line", key[2])
			}
			l.Deny = append(l.Deny, LabelDeny{Name: name, Hint: strings.TrimSpace(hint)})
		}
	}
	for i, r := range raw.Groups {
		where := fmt.Sprintf("labels.groups[%d]", i)
		g := LabelGroup{}
		if g.Name, err = oneLine(where+": name", r.Name, true); err != nil {
			return err
		}
		if err := CheckLabel(g.Name); err != nil {
			return fmt.Errorf("%s: the name is written like a label: %w", where, err)
		}
		where = "labels.groups." + g.Name
		if _, dup := l.Group(g.Name); dup {
			return fmt.Errorf("%s: the group is defined twice", where)
		}
		if g.Desc, err = oneLine(where+": desc (what the labels of the group are for)", r.Desc, true); err != nil {
			return err
		}
		if g.By, err = oneLine(where+": by", r.By, false); err != nil {
			return err
		}
		if len(r.Register) == 0 {
			return fmt.Errorf("%s: register is required (the roles that may add names: register = [\"manager\"])", where)
		}
		for _, role := range r.Register {
			if strings.TrimSpace(role) == "" {
				return fmt.Errorf("%s: register has an empty role", where)
			}
			if !contains(g.Register, role) {
				g.Register = append(g.Register, role)
			}
		}
		l.Groups = append(l.Groups, g)
	}
	for _, n := range l.Names {
		if _, ok := l.deny(n.Name); ok {
			return fmt.Errorf("labels: %q is in both labels.names and labels.deny", n.Name)
		}
	}
	cfg.Labels = l
	return nil
}

func (c Config) checkLabels() error {
	if c.Labels == nil {
		return nil
	}
	for _, d := range c.Labels.Deny {
		if kind, _, ok := c.builtinLabel(d.Name); ok {
			where := map[LabelKind]string{LabelPost: "a [post] name", LabelGuard: "in policy.guard_labels", LabelKeep: "used by keep-open"}[kind]
			return fmt.Errorf("labels.deny.%s: the label is %s, so it cannot be denied", key(d.Name), where)
		}
	}
	return nil
}

func (c Config) encodeLabels(b *strings.Builder) {
	l := c.Labels
	if l == nil {
		return
	}
	b.WriteString("\n[labels]\n")
	if l.HowToAdd != "" {
		fmt.Fprintf(b, "how_to_add = %s\n", quote(l.HowToAdd))
	}
	if len(l.Names) > 0 {
		b.WriteString("\n[labels.names]\n")
		for _, n := range l.Names {
			fmt.Fprintf(b, "%s = { desc = %s", key(n.Name), quote(n.Desc))
			if n.By != "" {
				fmt.Fprintf(b, ", by = %s", quote(n.By))
			}
			b.WriteString(" }\n")
		}
	}
	for _, g := range l.Groups {
		fmt.Fprintf(b, "\n[[labels.groups]]\nname = %s\ndesc = %s\n", quote(g.Name), quote(g.Desc))
		if g.By != "" {
			fmt.Fprintf(b, "by = %s\n", quote(g.By))
		}
		roles := make([]string, len(g.Register))
		for i, r := range g.Register {
			roles[i] = quote(r)
		}
		fmt.Fprintf(b, "register = [%s]\n", strings.Join(roles, ", "))
	}
	if len(l.Deny) > 0 {
		b.WriteString("\n[labels.deny]\n")
		for _, d := range l.Deny {
			fmt.Fprintf(b, "%s = %s\n", key(d.Name), quote(d.Hint))
		}
	}
}

// SimilarLabels returns up to three of the candidates that name is probably
// a typo of: at most two edits away, or one containing the other.
func SimilarLabels(name string, candidates []string) []string {
	type near struct {
		name string
		dist int
	}
	var found []near
	for _, c := range candidates {
		if c == name {
			continue
		}
		d := editDistance(name, c)
		if looksLikeTypo(name, c, d) {
			found = append(found, near{c, d})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].dist != found[j].dist {
			return found[i].dist < found[j].dist
		}
		return found[i].name < found[j].name
	})
	var out []string
	for i := 0; i < len(found) && i < 3; i++ {
		out = append(out, found[i].name)
	}
	return out
}

func looksLikeTypo(name, candidate string, dist int) bool {
	notWhollyDifferent := dist < max(len([]rune(name)), len([]rune(candidate)))
	if dist <= 2 && notWhollyDifferent {
		return true
	}
	longEnoughToContain := min(len([]rune(name)), len([]rune(candidate))) >= 3
	return longEnoughToContain && (strings.Contains(candidate, name) || strings.Contains(name, candidate))
}
