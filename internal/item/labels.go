package item

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

const labelHint = "a label is one word like docs or review; give several as a,b or repeat the flag"

// ParseLabels splits items at commas, trims spaces, drops empty ones and
// checks each label (see config.CheckLabel).
func ParseLabels(items []string) ([]string, error) {
	var out []string
	for _, it := range items {
		for _, l := range strings.Split(it, ",") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
	}
	return out, checkLabels(out)
}

func checkLabels(labels []string) error {
	for _, l := range labels {
		if err := config.CheckLabel(l); err != nil {
			return errs.New(errs.Usage, labelHint, "%s", err)
		}
	}
	return nil
}

func Registry(list []store.LabelName) map[string]config.Registered {
	reg := make(map[string]config.Registered, len(list))
	for _, l := range list {
		reg[l.Name] = config.Registered{Group: l.Group, Desc: l.Desc}
	}
	return reg
}

// CheckNewLabels returns an error with exit code 1 for the first label that
// [labels] does not allow. Only labels being put on are checked: removing a
// label, filtering by one and the labels an item already has are not.
func CheckNewLabels(cfg config.Config, role string, reg map[string]config.Registered, labels []string) error {
	if cfg.Labels == nil {
		return nil
	}
	for _, l := range labels {
		info := cfg.JudgeLabel(l, reg)
		switch {
		case info.Allowed():
			continue
		case info.Kind == config.LabelDenied:
			hint := info.Hint
			if hint == "" {
				hint = "see the labels that may be used: atask labels"
			}
			return errs.New(errs.Usage, hint, "label %q is not allowed (labels.deny)", l)
		}
		return errs.New(errs.Usage, refusedHint(cfg, role, reg, info), "label %q is not in [labels] (config.toml)", l)
	}
	return nil
}

func refusedHint(cfg config.Config, role string, reg map[string]config.Registered, info config.LabelInfo) string {
	var parts []string
	if info.Hint != "" {
		parts = append(parts, info.Hint)
	}
	var allowed []string
	for _, k := range cfg.KnownLabels(reg) {
		if k.Allowed() {
			allowed = append(allowed, k.Name)
		}
	}
	if near := config.SimilarLabels(info.Name, allowed); len(near) > 0 {
		parts = append(parts, "did you mean "+strings.Join(near, ", ")+"?")
	}
	var groups []string
	for _, g := range cfg.Labels.Groups {
		if contains(g.Register, role) {
			groups = append(groups, g.Name)
		}
	}
	switch len(groups) {
	case 0:
	case 1:
		parts = append(parts, fmt.Sprintf("to register it: atask labels add %s %s -d '<what it is for>'", groups[0], info.Name))
	default:
		parts = append(parts, fmt.Sprintf("to register it: atask labels add <%s> %s -d '<what it is for>'", strings.Join(groups, "|"), info.Name))
	}
	if cfg.Labels.HowToAdd != "" {
		parts = append(parts, cfg.Labels.HowToAdd)
	}
	if len(parts) == 0 {
		return "see the labels that may be used: atask labels"
	}
	return strings.Join(parts, "\n")
}

// AddLabels returns labels with add included, sorted and unique.
func AddLabels(labels, add []string) []string {
	set := map[string]bool{}
	for _, l := range labels {
		set[l] = true
	}
	for _, l := range add {
		set[l] = true
	}
	return sortedKeys(set)
}

// RemoveLabels returns labels without remove, sorted.
func RemoveLabels(labels, remove []string) []string {
	set := map[string]bool{}
	for _, l := range labels {
		set[l] = true
	}
	for _, l := range remove {
		delete(set, l)
	}
	return sortedKeys(set)
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for l := range set {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}
