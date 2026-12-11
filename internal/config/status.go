package config

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

type Kind string

const (
	KindBuiltIn     Kind = "built-in"
	KindParked      Kind = "parked"
	KindNotInConfig Kind = "not in config"
)

var BuiltinStatuses = []string{StatusOpen, StatusWaiting, StatusReview, StatusDone, StatusCancelled}

var builtinDesc = map[string]string{
	StatusOpen:      "To do: the assignee moves it forward.",
	StatusWaiting:   "Waiting for an answer: the assignee is the one to answer.",
	StatusReview:    "Finished work waiting for a check.",
	StatusDone:      "Finished.",
	StatusCancelled: "Closed without being done (the reason is a comment).",
}

var reservedStatuses = []string{"unfinished", "closed", "all"}

type Status struct {
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	Desc string `json:"desc"`
}

func (s Status) Parked() bool { return s.Kind == KindParked }

func defaultStatuses() []Status {
	out := make([]Status, len(BuiltinStatuses))
	for i, name := range BuiltinStatuses {
		out[i] = Status{Name: name, Kind: KindBuiltIn, Desc: builtinDesc[name]}
	}
	return out
}

func (c Config) Status(name string) (Status, bool) {
	for _, s := range c.Statuses {
		if s.Name == name {
			return s, true
		}
	}
	return Status{}, false
}

func (c Config) HasStatus(name string) bool {
	_, ok := c.Status(name)
	return ok
}

func (c Config) StatusNames() []string {
	names := make([]string, len(c.Statuses))
	for i, s := range c.Statuses {
		names[i] = s.Name
	}
	return names
}

type rawStatus struct {
	Kind *string `toml:"kind"`
	Desc *string `toml:"desc"`
}

func parseStatuses(md toml.MetaData, raw map[string]rawStatus, cfg *Config) error {
	if raw == nil {
		return nil
	}
	cfg.Statuses = defaultStatuses()
	for _, key := range md.Keys() {
		if len(key) != 2 || key[0] != "status" {
			continue
		}
		name, r := key[1], raw[key[1]]
		if contains(BuiltinStatuses, name) {
			if r.Kind != nil {
				return fmt.Errorf("status.%s: a built-in status takes only desc (remove kind)", name)
			}
			if r.Desc != nil && strings.TrimSpace(*r.Desc) != "" {
				for i := range cfg.Statuses {
					if cfg.Statuses[i].Name == name {
						cfg.Statuses[i].Desc = *r.Desc
					}
				}
			}
			continue
		}
		if err := CheckLabel(name); err != nil {
			return fmt.Errorf("status.%s: a status is named like a label: %w", name, err)
		}
		if contains(reservedStatuses, name) {
			return fmt.Errorf("status.%s: %q is reserved (atask web filters by %s)", name, name, strings.Join(reservedStatuses, ", "))
		}
		switch {
		case r.Kind == nil:
			return fmt.Errorf("status.%s: kind is required (kind = %q)", name, KindParked)
		case Kind(*r.Kind) != KindParked:
			return fmt.Errorf("status.%s: unknown kind %q (known: %s)", name, *r.Kind, KindParked)
		case r.Desc == nil || strings.TrimSpace(*r.Desc) == "":
			return fmt.Errorf("status.%s: desc is required (what the status is for)", name)
		}
		cfg.Statuses = append(cfg.Statuses, Status{Name: name, Kind: KindParked, Desc: *r.Desc})
	}
	return nil
}

func (c Config) encodeStatuses(b *strings.Builder) {
	for _, s := range c.Statuses {
		fmt.Fprintf(b, "\n[status.%s]\n", key(s.Name))
		if s.Kind != KindBuiltIn {
			fmt.Fprintf(b, "kind = %s\n", quote(string(s.Kind)))
		}
		fmt.Fprintf(b, "desc = %s\n", quote(s.Desc))
	}
}
