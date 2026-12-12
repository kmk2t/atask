// Package config loads .atask/config.toml and fills in defaults.
// A missing file is not an error: every setting has a default.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// FileName is the name of the config file inside a workspace directory.
const FileName = "config.toml"

// Item statuses.
const (
	StatusOpen      = "open"
	StatusWaiting   = "waiting"
	StatusReview    = "review"
	StatusDone      = "done"
	StatusCancelled = "cancelled"
)

// Operations a policy can deny.
const (
	OpAdd      = "add"
	OpPost     = "post"
	OpEdit     = "edit"
	OpDone     = "done"
	OpCancel   = "cancel"
	OpReopen   = "reopen"
	OpComment  = "comment"
	OpKeepOpen = "keep-open"
	OpReport   = "report"
)

// Ops lists every operation name.
var Ops = []string{OpAdd, OpPost, OpEdit, OpDone, OpCancel, OpReopen, OpComment, OpKeepOpen, OpReport}

// KeepLabel marks the item that says a thread's session should stay open.
const KeepLabel = "keep"

// MaxLabelLen is the longest label, in characters.
const MaxLabelLen = 40

// Config is the effective configuration.
type Config struct {
	Identity Identity `json:"identity"`
	Thread   Thread   `json:"thread"`
	Post     []Preset `json:"post"`
	Policy   Policy   `json:"policy"`
	Statuses []Status `json:"statuses"`
	Labels   *Labels  `json:"labels"`
	Outbound Outbound `json:"outbound"`
	// Assignees is nil when config.toml has no [assignees] (any name may be used).
	Assignees *Assignees `json:"assignees"`

	// Warnings are what Parse found wrong but harmless: keys this version
	// does not know (a typo is ignored, so the setting does not apply).
	// Not part of the effective config.
	Warnings []string `json:"-"`
}

// Identity decides who is acting.
type Identity struct {
	RoleEnv     string `toml:"role_env" json:"role_env"`
	DefaultRole string `toml:"default_role" json:"default_role"`
}

// Thread decides which thread a command acts on when --thread is not given.
type Thread struct {
	Env   string       `toml:"env" json:"env"`
	Rules []ThreadRule `toml:"rules" json:"rules"`
}

// ThreadRule maps a working directory to a thread name.
// Pattern is matched against the cwd with the home directory written as "~".
// Template may refer to named groups as {name}.
type ThreadRule struct {
	Pattern  string `toml:"pattern" json:"pattern"`
	Template string `toml:"template" json:"template"`

	re *regexp.Regexp
}

// Regexp returns the compiled pattern (valid after Load or Default).
func (r ThreadRule) Regexp() *regexp.Regexp { return r.re }

// Preset is what `atask post <name>` creates: an item with this status and
// assignee, labelled with the name.
type Preset struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Assignee string `json:"assignee"`
}

// Awaits reports whether items of this preset wait for someone
// (an answer or a check).
func (p Preset) Awaits() bool { return p.Status == StatusWaiting || p.Status == StatusReview }

// Policy limits what each role may change. Roles that are not listed may do
// everything, so the default (no roles) has no limits.
type Policy struct {
	// GuardLabels are labels that protect an item: a role marked Guarded
	// may only comment on such an item or put it in review, and may neither
	// add nor remove these labels.
	GuardLabels []string              `json:"guard_labels"`
	Roles       map[string]RolePolicy `json:"roles"`
}

// Outbound is what the agent plugin's outbound guard keeps out of text sent to
// outside services (GitHub, mail, documents, other task trackers). atask checks
// every report against words and patterns (internal/outbound); the plugin reads them
// from `atask config show --format json`.
// The plugin finds item numbers, the session's thread and the [post] names on
// its own; these keys add what only the user knows.
type Outbound struct {
	// Words are fixed strings (matched ignoring case), such as local paths
	// or the names of tools that only exist on this machine.
	Words []string `toml:"words" json:"words"`
	// Patterns are regular expressions. The plugin matches them with awk, so
	// they must also be POSIX extended regular expressions: no (?i), \d, \b
	// or lookaround.
	Patterns []string `toml:"patterns" json:"patterns"`
	// ExemptRepos are GitHub repositories (owner/repo) whose subject is this
	// workflow itself: only item numbers are checked there.
	ExemptRepos []string `toml:"exempt_repos" json:"exempt_repos"`
	// SkipTools are regular expressions for tool names the guard does not
	// look at, such as MCP servers that only act on this machine.
	SkipTools []string `toml:"skip_tools" json:"skip_tools"`
	// AlwaysWordsFile is a local file of words (one per line) that are
	// refused in every repository, exempt ones too, such as personal names.
	// Only its path is in the config, so the words stay out of anything
	// that shows or shares the config. An absolute path or one that starts
	// with "~/"; a file that does not exist adds nothing.
	AlwaysWordsFile string `toml:"always_words_file" json:"always_words_file"`
}

// RolePolicy is the limit for one role. Deny lists operation names or "*";
// Ask is shown when an operation is refused, to say who can do it instead.
type RolePolicy struct {
	Deny    []string `toml:"deny" json:"deny"`
	Ask     string   `toml:"ask" json:"ask,omitempty"`
	Guarded bool     `toml:"guarded" json:"guarded,omitempty"` // bound by Policy.GuardLabels
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		Identity: Identity{RoleEnv: "ATASK_ROLE", DefaultRole: "human"},
		Thread:   Thread{Env: "ATASK_THREAD", Rules: []ThreadRule{}},
		Post: []Preset{
			{Name: "start", Status: StatusDone},
			{Name: "decision", Status: StatusDone},
			{Name: "question", Status: StatusWaiting},
			{Name: "request", Status: StatusWaiting},
			{Name: "blocker", Status: StatusWaiting},
			{Name: "done", Status: StatusReview},
		},
		Policy:   Policy{GuardLabels: []string{}, Roles: map[string]RolePolicy{}},
		Statuses: defaultStatuses(),
		Outbound: Outbound{Words: []string{}, Patterns: []string{}, ExemptRepos: []string{}, SkipTools: []string{}},
	}
}

// Preset looks up a preset by name.
func (c Config) Preset(name string) (Preset, bool) {
	for _, p := range c.Post {
		if p.Name == name {
			return p, true
		}
	}
	return Preset{}, false
}

// PresetNames lists the preset names in order.
func (c Config) PresetNames() []string {
	names := make([]string, len(c.Post))
	for i, p := range c.Post {
		names[i] = p.Name
	}
	return names
}

// AwaitingNames lists the presets whose items wait for someone, in order.
func (c Config) AwaitingNames() []string {
	names := []string{}
	for _, p := range c.Post {
		if p.Awaits() {
			names = append(names, p.Name)
		}
	}
	return names
}

// Load reads path on top of the defaults. A missing file yields the defaults.
// The second result reports whether the file existed.
func Load(path string) (Config, bool, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, false, cfg.compile()
	}
	if err != nil {
		return cfg, false, err
	}
	if err := Parse(string(data), &cfg); err != nil {
		return cfg, true, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, true, nil
}

// Parse decodes TOML into cfg (which should hold the defaults) and validates
// it. Keys that are not set keep their current values. Sections this version
// does not know ([ticket], [history], [import], [messages] of 0.x) are skipped.
func Parse(data string, cfg *Config) error {
	var raw struct {
		Identity *struct {
			RoleEnv     *string `toml:"role_env"`
			DefaultRole *string `toml:"default_role"`
		} `toml:"identity"`
		Thread *struct {
			Env   *string      `toml:"env"`
			Rules []ThreadRule `toml:"rules"`
		} `toml:"thread"`
		Post map[string]struct {
			Status   string `toml:"status"`
			Assignee string `toml:"assignee"`
		} `toml:"post"`
		Inbox *struct { // 0.x
			Kinds []struct {
				Name        string `toml:"name"`
				AwaitsReply bool   `toml:"awaits_reply"`
			} `toml:"kinds"`
		} `toml:"inbox"`
		Policy *struct {
			GuardLabels []string              `toml:"guard_labels"`
			Roles       map[string]RolePolicy `toml:"roles"`
		} `toml:"policy"`
		Status    map[string]rawStatus `toml:"status"`
		Labels    *rawLabels           `toml:"labels"`
		Outbound  *Outbound            `toml:"outbound"`
		Assignees *rawAssignees        `toml:"assignees"`
	}
	md, err := toml.Decode(data, &raw)
	if err != nil {
		return err
	}
	cfg.Warnings = unknownKeys(md.Undecoded())
	if err := parseStatuses(md, raw.Status, cfg); err != nil {
		return err
	}
	if err := parseLabels(md, raw.Labels, cfg); err != nil {
		return err
	}
	if err := parseAssignees(md, raw.Assignees, cfg); err != nil {
		return err
	}
	if raw.Identity != nil {
		set(&cfg.Identity.RoleEnv, raw.Identity.RoleEnv)
		set(&cfg.Identity.DefaultRole, raw.Identity.DefaultRole)
	}
	if raw.Thread != nil {
		set(&cfg.Thread.Env, raw.Thread.Env)
		if raw.Thread.Rules != nil {
			cfg.Thread.Rules = raw.Thread.Rules
		}
	}
	switch {
	case md.IsDefined("post"):
		// [post] replaces the built-in presets as a whole, in file order.
		cfg.Post = []Preset{}
		for _, key := range md.Keys() {
			if len(key) != 2 || key[0] != "post" {
				continue
			}
			p := raw.Post[key[1]]
			cfg.Post = append(cfg.Post, Preset{Name: key[1], Status: p.Status, Assignee: p.Assignee})
		}
	case raw.Inbox != nil && raw.Inbox.Kinds != nil:
		// 0.x: kinds that await a reply were created open.
		cfg.Post = []Preset{}
		for _, k := range raw.Inbox.Kinds {
			p := Preset{Name: k.Name, Status: StatusDone}
			if k.AwaitsReply {
				p.Status = StatusWaiting
				if k.Name == "done" {
					p.Status = StatusReview
				}
			}
			cfg.Post = append(cfg.Post, p)
		}
	}
	if raw.Policy != nil && raw.Policy.GuardLabels != nil {
		cfg.Policy.GuardLabels = []string{}
		for _, l := range raw.Policy.GuardLabels {
			if err := CheckLabel(l); err != nil {
				return fmt.Errorf("policy.guard_labels: %w", err)
			}
			if !contains(cfg.Policy.GuardLabels, l) {
				cfg.Policy.GuardLabels = append(cfg.Policy.GuardLabels, l)
			}
		}
	}
	if raw.Policy != nil && raw.Policy.Roles != nil {
		cfg.Policy.Roles = map[string]RolePolicy{}
		for role, rp := range raw.Policy.Roles {
			deny := []string{}
			for _, name := range rp.Deny {
				ops, err := denyOps(name)
				if err != nil {
					return fmt.Errorf("policy.roles.%s.deny: %w", role, err)
				}
				for _, op := range ops {
					if !contains(deny, op) {
						deny = append(deny, op)
					}
				}
			}
			cfg.Policy.Roles[role] = RolePolicy{Deny: deny, Ask: rp.Ask, Guarded: rp.Guarded}
		}
	}
	if o := raw.Outbound; o != nil {
		for _, l := range []struct {
			dst *[]string
			src []string
		}{{&cfg.Outbound.Words, o.Words}, {&cfg.Outbound.Patterns, o.Patterns},
			{&cfg.Outbound.ExemptRepos, o.ExemptRepos}, {&cfg.Outbound.SkipTools, o.SkipTools}} {
			if l.src != nil {
				*l.dst = l.src
			}
		}
		if md.IsDefined("outbound", "always_words_file") {
			cfg.Outbound.AlwaysWordsFile = o.AlwaysWordsFile
		}
	}
	return cfg.compile()
}

// legacyOps maps the operation names of 0.x to the current ones.
var legacyOps = map[string][]string{
	"entry.post":       {OpPost},
	"entry.resolve":    {OpDone},
	"entry.close":      {OpDone},
	"entry.reopen":     {OpReopen},
	"entry.*":          {OpPost, OpDone, OpReopen},
	"thread.keep-open": {OpKeepOpen},
	"thread.*":         {OpKeepOpen},
	"todo.add":         {OpAdd},
	"todo.set":         {OpEdit},
	"todo.done":        {OpDone},
	"todo.cancel":      {OpCancel},
	"todo.merge":       {OpCancel},
	"todo.*":           {OpAdd, OpEdit, OpDone, OpCancel, OpReopen},
}

// denyOps turns one entry of a deny list into operation names. Unknown names
// are errors, so a typo does not silently allow everything.
func denyOps(name string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "*" || contains(Ops, name) {
		return []string{name}, nil
	}
	if ops, ok := legacyOps[name]; ok {
		return ops, nil
	}
	if strings.HasPrefix(name, "ticket.") { // 0.x: tickets are gone
		return nil, nil
	}
	return nil, fmt.Errorf("unknown operation %q (known: %s, *)", name, strings.Join(Ops, ", "))
}

func (c *Config) compile() error {
	if c.Identity.DefaultRole == "" {
		return errors.New("identity.default_role must not be empty")
	}
	seen := map[string]bool{}
	for _, p := range c.Post {
		if err := CheckLabel(p.Name); err != nil {
			return fmt.Errorf("post: the name is used as a label: %w", err)
		}
		if p.Name == KeepLabel {
			return fmt.Errorf("post.%s: the label %q is reserved for keep-open", p.Name, KeepLabel)
		}
		if seen[p.Name] {
			return fmt.Errorf("post: duplicate name %q", p.Name)
		}
		seen[p.Name] = true
		if !c.HasStatus(p.Status) {
			return fmt.Errorf("post.%s: status must be one of %s (got %q)", p.Name, strings.Join(c.StatusNames(), ", "), p.Status)
		}
		if strings.ContainsAny(p.Assignee, "\t\r\n") {
			return fmt.Errorf("post.%s: assignee must be a single line without tabs", p.Name)
		}
	}
	for i := range c.Thread.Rules {
		r := &c.Thread.Rules[i]
		if r.Pattern == "" || r.Template == "" {
			return fmt.Errorf("thread.rules[%d]: pattern and template are required", i)
		}
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return fmt.Errorf("thread.rules[%d]: %w", i, err)
		}
		if err := checkTemplate(re, r.Template); err != nil {
			return fmt.Errorf("thread.rules[%d]: %w", i, err)
		}
		r.re = re
	}
	if err := c.checkLabels(); err != nil {
		return err
	}
	if err := c.checkAssignees(); err != nil {
		return err
	}
	return c.Outbound.check()
}

// outboundRepo is owner/repo as GitHub allows them.
var outboundRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)

// outboundUnportable finds what Go accepts but awk does not.
var outboundUnportable = regexp.MustCompile(`\(\?|\\[dDwWsSbBAzQE]`)

func (o Outbound) check() error {
	for i, w := range o.Words {
		if strings.TrimSpace(w) == "" || strings.ContainsAny(w, "\t\r\n") {
			return fmt.Errorf("outbound.words[%d]: must be a single line that is not blank", i)
		}
	}
	for name, list := range map[string][]string{"patterns": o.Patterns, "skip_tools": o.SkipTools} {
		for i, p := range list {
			if p == "" || strings.ContainsAny(p, "\t\r\n") {
				return fmt.Errorf("outbound.%s[%d]: must be a single line that is not empty", name, i)
			}
			if _, err := regexp.Compile(p); err != nil {
				return fmt.Errorf("outbound.%s[%d]: %w", name, i, err)
			}
			if m := outboundUnportable.FindString(p); m != "" {
				return fmt.Errorf("outbound.%s[%d]: %q is not a POSIX extended regular expression (the plugin matches with awk)", name, i, m)
			}
		}
	}
	for i, r := range o.ExemptRepos {
		if !outboundRepo.MatchString(r) {
			return fmt.Errorf("outbound.exempt_repos[%d]: must be owner/repo (got %q)", i, r)
		}
	}
	if f := o.AlwaysWordsFile; f != "" {
		if strings.ContainsAny(f, "\t\r\n") || !strings.HasPrefix(f, "/") && !strings.HasPrefix(f, "~/") {
			return fmt.Errorf("outbound.always_words_file: must be an absolute path or start with ~/ (got %q)", f)
		}
	}
	return nil
}

// CheckLabel checks one label: a single word (no spaces or commas) of at
// most MaxLabelLen characters that does not start with "-", "+" or "@"
// (filters write "+label" and "@assignee").
func CheckLabel(l string) error {
	switch {
	case l == "":
		return errors.New("a label must not be empty")
	case strings.ContainsRune(l, ',') || strings.IndexFunc(l, unicode.IsSpace) >= 0:
		return fmt.Errorf("label %q must not contain spaces or commas", l)
	case strings.HasPrefix(l, "-") || strings.HasPrefix(l, "+") || strings.HasPrefix(l, "@"):
		return fmt.Errorf("label %q must not start with -, + or @", l)
	case len([]rune(l)) > MaxLabelLen:
		return fmt.Errorf("label %q is longer than %d characters", l, MaxLabelLen)
	}
	return nil
}

func set(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Encode writes the effective config as TOML (in the current form, also when
// the file uses the 0.x one).
func (c Config) Encode() string {
	var b strings.Builder
	fmt.Fprintf(&b, "[identity]\nrole_env = %s\ndefault_role = %s\n", quote(c.Identity.RoleEnv), quote(c.Identity.DefaultRole))
	fmt.Fprintf(&b, "\n[thread]\nenv = %s\n", quote(c.Thread.Env))
	for _, r := range c.Thread.Rules {
		fmt.Fprintf(&b, "\n[[thread.rules]]\npattern = %s\ntemplate = %s\n", quote(r.Pattern), quote(r.Template))
	}
	b.WriteString("\n[post]\n")
	for _, p := range c.Post {
		fmt.Fprintf(&b, "%s = { status = %s", key(p.Name), quote(p.Status))
		if p.Assignee != "" {
			fmt.Fprintf(&b, ", assignee = %s", quote(p.Assignee))
		}
		b.WriteString(" }\n")
	}
	c.encodeStatuses(&b)
	if len(c.Policy.GuardLabels) > 0 {
		labels := make([]string, len(c.Policy.GuardLabels))
		for i, l := range c.Policy.GuardLabels {
			labels[i] = quote(l)
		}
		fmt.Fprintf(&b, "\n[policy]\nguard_labels = [%s]\n", strings.Join(labels, ", "))
	}
	for _, role := range sortedRoles(c.Policy.Roles) {
		rp := c.Policy.Roles[role]
		deny := make([]string, len(rp.Deny))
		for i, d := range rp.Deny {
			deny[i] = quote(d)
		}
		fmt.Fprintf(&b, "\n[policy.roles.%s]\ndeny = [%s]\n", key(role), strings.Join(deny, ", "))
		if rp.Ask != "" {
			fmt.Fprintf(&b, "ask = %s\n", quote(rp.Ask))
		}
		if rp.Guarded {
			b.WriteString("guarded = true\n")
		}
	}
	c.encodeLabels(&b)
	c.encodeAssignees(&b)
	o := c.Outbound
	if len(o.Words)+len(o.Patterns)+len(o.ExemptRepos)+len(o.SkipTools) > 0 || o.AlwaysWordsFile != "" {
		b.WriteString("\n[outbound]\n")
		for _, kv := range []struct {
			name string
			list []string
		}{{"words", o.Words}, {"patterns", o.Patterns}, {"exempt_repos", o.ExemptRepos}, {"skip_tools", o.SkipTools}} {
			if len(kv.list) == 0 {
				continue
			}
			q := make([]string, len(kv.list))
			for i, s := range kv.list {
				q[i] = quote(s)
			}
			fmt.Fprintf(&b, "%s = [%s]\n", kv.name, strings.Join(q, ", "))
		}
		if o.AlwaysWordsFile != "" {
			fmt.Fprintf(&b, "always_words_file = %s\n", quote(o.AlwaysWordsFile))
		}
	}
	return b.String()
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func key(s string) string {
	if bareKey.MatchString(s) {
		return s
	}
	return quote(s)
}

// quote writes s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func sortedRoles(m map[string]RolePolicy) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	// insertion sort: a handful of roles
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names
}

// Template is written by `atask init`. Everything is commented out so the
// defaults apply until the user changes something.
const Template = `# atask configuration. Every key is optional; the values shown are the defaults.

# [identity]
# role_env     = "ATASK_ROLE"   # environment variable that holds the acting role
# default_role = "human"        # role when the variable is not set

# [thread]
# env = "ATASK_THREAD"          # environment variable that holds the thread name
# Rules that derive a thread name from the working directory (the home
# directory is written as "~"). The first matching rule wins.
# [[thread.rules]]
# pattern  = "^~/work/(?P<repo>[^/]+)/(?P<task>[^/]+)"
# template = "{repo}__{task}"

# What "atask post <name>" creates: an item with this status and assignee,
# labelled with the name. Writing [post] replaces the whole list.
# [post]
# start    = { status = "done" }      # reports that need no answer
# decision = { status = "done" }
# question = { status = "waiting" }   # add assignee = "lead" to say whose turn it is
# request  = { status = "waiting" }
# blocker  = { status = "waiting" }
# done     = { status = "review" }

# Statuses. The five built-in ones (open, waiting, review, done, cancelled)
# take only desc, a one-line description. An added status takes
# kind = "parked" and desc: the item is put aside (not finished, not waiting
# for an answer, not in the default lists; atask ls -s <name> shows it).
# "atask statuses" lists them all.
# [status.open]
# desc = "To do: the assignee moves it forward."
# [status.backlog]
# kind = "parked"
# desc = "Not now; moved back with atask edit <n> -s open"

# Operations each role may not do (exit code 4). Roles that are not listed
# may do everything. Operations: add, post, edit, done, cancel, reopen,
# comment, keep-open, report; "*" is all of them.
# [policy.roles.worker]
# deny = ["add", "edit", "done", "cancel", "reopen"]
# ask  = "ask the lead to do it"   # shown when an operation is refused
# guarded = true                   # bound by guard_labels (below)

# Items with a guard label may be changed, closed, cancelled and reopened only
# by roles that are not "guarded". A guarded role may still comment on such an
# item and put it in review (status review), and may neither add nor remove the
# guard label. Items without the label are not affected.
# [policy]
# guard_labels = ["feature"]

# The labels items may carry, each with what it is for (desc) and who puts it
# on (by). Without [labels] any label may be used. With it, add -l and edit -l
# refuse every other label (exit code 1); the [post] names, guard_labels and
# keep are always allowed. "atask labels" lists them with their numbers of items.
# The names of a group are registered with a description by the roles in its
# register: atask labels add repo <name> -d "<what it is for>".
# [labels]
# how_to_add = "ask the lead to add it to [labels] in config.toml"   # last part of the hint
# [labels.names]                       # labels one by one
# review = { desc = "needs a second look before it is closed", by = "lead" }
# [[labels.groups]]                    # a kind of label; the names are registered
# name     = "repo"
# desc     = "the repository the item is about"
# by       = "lead"
# register = ["lead"]
# [labels.deny]                        # refused, with what to do instead
# later = "use a status for this: atask edit <n> -s backlog"

# Who an item is waiting for. The assignee is whoever has the turn now; an item
# that just sits there has no assignee. Without [assignees] any name may be
# used. With it, add -a and edit -a refuse every other name (exit code 1);
# -a "" always clears the assignee. kind is "person" or "agent" (the default);
# "atask board" shows whose turn it is. "atask assignees" lists the names.
# [assignees]
# how_to_add = "ask the lead to add the name to [assignees] in config.toml"   # last part of the hint
# [assignees.names]
# alice = { kind = "person", desc = "The human: does it (open) or answers it (waiting, review)" }
# lead  = { kind = "agent",  desc = "The coordinator: answers, checks and hands out work" }
# [[assignees.shapes]]                 # {part}: one or more characters other than "/" and white space
# shape = "worker:{repo}/{task}"
# kind  = "agent"
# desc  = "A worker session that has the item in hand"
`
