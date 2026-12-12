package item

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

func noLabels(what string) error {
	return errs.New(errs.Usage, "write [labels] with [[labels.groups]] in config.toml (see: atask config show)",
		"%s: config.toml has no [labels]", what)
}

// CheckRegister returns an error with exit code 4 when role may not add
// names to the group (it is not in the group's register).
func CheckRegister(cfg config.Config, role string, g config.LabelGroup) error {
	if contains(g.Register, role) {
		return nil
	}
	hint := cfg.Policy.Roles[role].Ask
	if hint == "" {
		hint = "ask someone with role " + strings.Join(g.Register, " or ") + " to do it"
	}
	return errs.New(errs.Policy, hint, "role %q may not register labels in the group %q (labels.groups register)", role, g.Name)
}

func (s *Service) group(name string) (config.LabelGroup, error) {
	if s.Config.Labels == nil {
		return config.LabelGroup{}, noLabels("labels add")
	}
	g, ok := s.Config.Labels.Group(name)
	if !ok {
		known := strings.Join(s.Config.Labels.GroupNames(), ", ")
		if known == "" {
			known = "none"
		}
		return g, errs.New(errs.Usage, "groups: "+known+" ([[labels.groups]] in config.toml)", "unknown label group %q", name)
	}
	return g, nil
}

// RegisterLabel adds name to a group with a description, or changes the
// description when it is already in that group. It reports whether the name
// was registered before.
func (s *Service) RegisterLabel(ctx context.Context, group, name, desc string) (bool, error) {
	g, err := s.group(group)
	if err != nil {
		return false, err
	}
	if err := CheckRegister(s.Config, s.Actor, g); err != nil {
		return false, err
	}
	desc = strings.TrimSpace(desc)
	switch {
	case desc == "":
		return false, errs.New(errs.Usage, fmt.Sprintf("say what the label is for: atask labels add %s %s -d '<what it is for>'", group, name),
			"a registered label needs a description (-d)")
	case strings.ContainsAny(desc, "\r\n"):
		return false, errs.New(errs.Usage, "write one line", "the description must be a single line")
	}
	if err := checkLabels([]string{name}); err != nil {
		return false, err
	}
	existed := false
	now := s.Now()
	if s.BeforeWrite != nil {
		s.BeforeWrite(now)
	}
	err = s.Store.Write(ctx, func(tx *store.Tx) error {
		list, err := tx.LabelNames()
		if err != nil {
			return err
		}
		reg := Registry(list)
		if r, ok := reg[name]; ok && r.Group != group {
			return errs.New(errs.Usage, fmt.Sprintf("a label belongs to one group; to move it: atask labels rm %s, then add it again", name),
				"label %q is registered in the group %q", name, r.Group)
		}
		info := s.Config.JudgeLabel(name, nil)
		switch info.Kind {
		case config.LabelDenied:
			return errs.New(errs.Usage, "remove it from [labels.deny] in config.toml first", "label %q is in labels.deny", name)
		case config.LabelNames:
			return errs.New(errs.Usage, "it is allowed already; its description is in config.toml", "label %q is in labels.names", name)
		case config.LabelPost, config.LabelGuard, config.LabelKeep:
			return errs.New(errs.Usage, "it is allowed already", "label %q is a label atask uses (%s)", name, info.Kind)
		}
		l := store.LabelName{Name: name, Group: group, Desc: desc, CreatedBy: s.Actor, CreatedAt: now.Format(TimeLayout)}
		for _, old := range list {
			if old.Name == name {
				existed = true
			}
		}
		return tx.PutLabelName(l)
	})
	return existed, err
}

// UnregisterLabel removes a registered name. It must not be on any item.
func (s *Service) UnregisterLabel(ctx context.Context, name string) error {
	if s.Config.Labels == nil {
		return noLabels("labels rm")
	}
	now := s.Now()
	if s.BeforeWrite != nil {
		s.BeforeWrite(now)
	}
	return s.Store.Write(ctx, func(tx *store.Tx) error {
		l, err := tx.LabelName(name)
		if errors.Is(err, store.ErrNotFound) {
			return errs.New(errs.NotFound, "see the registered labels: atask labels", "label %q is not registered", name)
		}
		if err != nil {
			return err
		}
		g, ok := s.Config.Labels.Group(l.Group)
		check := CheckTidy(s.Config, s.Actor)
		if ok {
			check = CheckRegister(s.Config, s.Actor, g)
		}
		if check != nil {
			return check
		}
		used, err := tx.List(store.Filter{Labels: []string{name}})
		if err != nil {
			return err
		}
		if len(used) > 0 {
			return errs.New(errs.State,
				fmt.Sprintf("see them with: atask ls -l %s --all; take it off with atask edit <n> --unlabel %s, or move it with atask labels merge %s <label>", name, name, name),
				"label %q is on %d item(s)", name, len(used))
		}
		return tx.DeleteLabelName(name)
	})
}

// CheckTidy returns an error with exit code 4 when role may not tidy the
// labels of every item (labels merge --apply, labels --prune --apply): it
// needs edit, and a guarded role may not touch the items with a guard label.
func CheckTidy(cfg config.Config, role string) error { return checkEveryItem(cfg, role, "labels") }

// CheckRename is CheckTidy for assignees rename --apply.
func CheckRename(cfg config.Config, role string) error { return checkEveryItem(cfg, role, "assignees") }

func checkEveryItem(cfg config.Config, role, what string) error {
	if err := Check(cfg, role, config.OpEdit); err != nil {
		return err
	}
	if Guarded(cfg, role) {
		return errs.New(errs.Policy, guardHint(cfg, role, "ask a role that is not guarded to do it"),
			"role %q may not change the %s of every item: it is bound by policy.guard_labels", role, what)
	}
	return nil
}

// CheckMergeTarget returns an error with exit code 1 when the label to merge
// into may not be put on items.
func CheckMergeTarget(cfg config.Config, role string, reg map[string]config.Registered, from, to string) error {
	if err := checkLabels([]string{from, to}); err != nil {
		return err
	}
	if from == to {
		return errs.New(errs.Usage, "give two different labels", "nothing to merge: %q into itself", from)
	}
	return CheckNewLabels(cfg, role, reg, []string{to})
}

// Tidy is what merging or pruning changed (or would change).
type Tidy struct {
	Items   int            `json:"items"`   // items whose labels change
	Removed map[string]int `json:"removed"` // label → items it is taken off
	Added   int            `json:"added"`   // items the merge target is put on
}

// MergeLabel takes from off every item and puts to on in its place, in one
// transaction. updated_at is kept.
func (s *Service) MergeLabel(ctx context.Context, from, to string) (Tidy, error) {
	res := Tidy{Removed: map[string]int{}}
	if err := CheckTidy(s.Config, s.Actor); err != nil {
		return res, err
	}
	if s.BeforeWrite != nil {
		s.BeforeWrite(s.Now())
	}
	err := s.Store.Write(ctx, func(tx *store.Tx) error {
		list, err := tx.LabelNames()
		if err != nil {
			return err
		}
		if err := CheckMergeTarget(s.Config, s.Actor, Registry(list), from, to); err != nil {
			return err
		}
		res, err = mergeIn(tx, from, to, true)
		return err
	})
	return res, err
}

// PlanMerge is MergeLabel without writing.
func PlanMerge(ctx context.Context, st *store.Store, from, to string) (Tidy, error) {
	var res Tidy
	err := st.Read(ctx, func(tx *store.Tx) error {
		var err error
		res, err = mergeIn(tx, from, to, false)
		return err
	})
	return res, err
}

func mergeIn(tx *store.Tx, from, to string, apply bool) (Tidy, error) {
	res := Tidy{Removed: map[string]int{}}
	items, err := tx.List(store.Filter{Labels: []string{from}, ByID: true})
	if err != nil {
		return res, err
	}
	for _, it := range items {
		res.Items++
		res.Removed[from]++
		if !it.HasLabel(to) {
			res.Added++
		}
		if apply {
			if err := tx.SetLabels(it.ID, AddLabels(RemoveLabels(it.Labels, []string{from}), []string{to})); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// PruneLabels takes every label the config does not allow (labels.deny and
// labels not in [labels]) off every item, in one transaction. updated_at is
// kept. Without [labels] nothing is removed.
func (s *Service) PruneLabels(ctx context.Context) (Tidy, error) {
	res := Tidy{Removed: map[string]int{}}
	if err := CheckTidy(s.Config, s.Actor); err != nil {
		return res, err
	}
	if s.BeforeWrite != nil {
		s.BeforeWrite(s.Now())
	}
	err := s.Store.Write(ctx, func(tx *store.Tx) error {
		var err error
		res, err = pruneIn(tx, s.Config, true)
		return err
	})
	return res, err
}

// PlanPrune is PruneLabels without writing.
func PlanPrune(ctx context.Context, st *store.Store, cfg config.Config) (Tidy, error) {
	var res Tidy
	err := st.Read(ctx, func(tx *store.Tx) error {
		var err error
		res, err = pruneIn(tx, cfg, false)
		return err
	})
	return res, err
}

func pruneIn(tx *store.Tx, cfg config.Config, apply bool) (Tidy, error) {
	res := Tidy{Removed: map[string]int{}}
	if cfg.Labels == nil {
		return res, nil
	}
	list, err := tx.LabelNames()
	if err != nil {
		return res, err
	}
	reg := Registry(list)
	verdict := map[string]bool{}
	allowed := func(l string) bool {
		ok, seen := verdict[l]
		if !seen {
			ok = cfg.JudgeLabel(l, reg).Allowed()
			verdict[l] = ok
		}
		return ok
	}
	items, err := tx.List(store.Filter{ByID: true})
	if err != nil {
		return res, err
	}
	for _, it := range items {
		var drop []string
		for _, l := range it.Labels {
			if !allowed(l) {
				drop = append(drop, l)
				res.Removed[l]++
			}
		}
		if len(drop) == 0 {
			continue
		}
		res.Items++
		if apply {
			if err := tx.SetLabels(it.ID, RemoveLabels(it.Labels, drop)); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}
