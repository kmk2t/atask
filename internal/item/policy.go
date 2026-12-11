package item

import (
	"sort"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

// Allowed reports whether role may perform op (one of config.Ops). Roles
// that are not configured may do everything. Reading is never limited.
func Allowed(cfg config.Config, role, op string) bool {
	for _, d := range cfg.Policy.Roles[role].Deny {
		if d == "*" || d == op {
			return false
		}
	}
	return true
}

// Check returns an error with exit code 4 when role may not perform op.
// The hint says who to ask: the role's "ask" text, or the roles that may do it.
func Check(cfg config.Config, role, op string) error {
	if Allowed(cfg, role, op) {
		return nil
	}
	hint := cfg.Policy.Roles[role].Ask
	if hint == "" {
		roles := []string{}
		for r := range cfg.Policy.Roles {
			roles = append(roles, r)
		}
		sort.Strings(roles)
		var who []string
		for _, r := range append([]string{cfg.Identity.DefaultRole}, roles...) {
			if r != role && !contains(who, r) && Allowed(cfg, r, op) {
				who = append(who, r)
			}
		}
		if len(who) == 0 {
			hint = "no configured role may do this; change [policy] in config.toml"
		} else {
			hint = "ask someone with role " + strings.Join(who, " or ") + " to do it"
		}
	}
	return errs.New(errs.Policy, hint, "role %q may not do %s (policy.roles.%s.deny)", role, op, role)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Guarded reports whether role is bound by the guard labels.
func Guarded(cfg config.Config, role string) bool {
	return cfg.Policy.Roles[role].Guarded && len(cfg.Policy.GuardLabels) > 0
}

// guardLabel returns the first guard label among labels.
func guardLabel(cfg config.Config, labels []string) (string, bool) {
	for _, g := range cfg.Policy.GuardLabels {
		if contains(labels, g) {
			return g, true
		}
	}
	return "", false
}

// guardHint says what a guarded role can do instead.
func guardHint(cfg config.Config, role, instead string) string {
	if ask := cfg.Policy.Roles[role].Ask; ask != "" {
		return ask
	}
	return instead
}

// CheckLabels returns an error with exit code 4 when role is guarded and
// labels (to be added or removed) include a guard label. Without this a
// guarded role could take the label off and then close the item.
func CheckLabels(cfg config.Config, role string, labels []string) error {
	if !Guarded(cfg, role) {
		return nil
	}
	if g, ok := guardLabel(cfg, labels); ok {
		return errs.New(errs.Policy, guardHint(cfg, role, "ask a role that is not guarded to add or remove the label"),
			"role %q may not add or remove the label %q (policy.guard_labels)", role, g)
	}
	return nil
}

// CheckItem returns an error with exit code 4 when role is guarded and it
// has a guard label: such an item may only be commented on or put in review
// (op is config.OpEdit with onlyReview true, or config.OpComment).
func CheckItem(cfg config.Config, role, op string, it store.Item, onlyReview bool) error {
	if !Guarded(cfg, role) || op == config.OpComment || op == config.OpKeepOpen {
		return nil
	}
	g, ok := guardLabel(cfg, it.Labels)
	if !ok || (op == config.OpEdit && onlyReview && !Closed(it.Status)) {
		return nil
	}
	return errs.New(errs.Policy, guardHint(cfg, role, "comment on the item and set it to review: atask edit "+Ref(it.ID)+" --status review"),
		"role %q may not %s item %s: it has the label %q (policy.guard_labels)", role, op, Ref(it.ID), g)
}
