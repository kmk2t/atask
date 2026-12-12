package item

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

// CheckAssignee returns an error with exit code 1 when name may not be given
// to an item: it is not one line without tabs, or [assignees] does not allow
// it. No assignee ("") is always allowed.
func CheckAssignee(cfg config.Config, name string) error {
	if err := checkAssigneeText(name); err != nil {
		return err
	}
	if cfg.JudgeAssignee(name).Allowed {
		return nil
	}
	return errs.New(errs.Usage, assigneeHint(cfg, name), "assignee %q is not allowed by [assignees] (config.toml)", name)
}

func assigneeHint(cfg config.Config, name string) string {
	var parts []string
	var fixed []string
	for _, n := range cfg.Assignees.Names {
		fixed = append(fixed, n.Name)
	}
	if near := config.SimilarLabels(name, fixed); len(near) > 0 {
		parts = append(parts, "did you mean "+strings.Join(near, ", ")+"?")
	}
	parts = append(parts, "allowed: "+strings.Join(cfg.Assignees.AllowedNames(), ", ")+" (atask assignees)",
		`-a "" clears the assignee`)
	if cfg.Assignees.HowToAdd != "" {
		parts = append(parts, cfg.Assignees.HowToAdd)
	}
	return strings.Join(parts, "\n")
}

// CheckRenameAssignees returns an error with exit code 4 when role may not
// rename the assignees of every item: what CheckTidy asks of labels merge.
func CheckRenameAssignees(cfg config.Config, role string) error {
	return checkEveryItem(cfg, role, "assignees")
}

// Rename is what `atask assignees rename` changes (or would change).
type Rename struct {
	From  string      `json:"from"`
	To    string      `json:"to"`
	Names []RenameRow `json:"names"` // one per assignee that changes, by name
	Items int         `json:"items"`
	Open  int         `json:"open"` // of Items, the ones that are not done or cancelled
}

type RenameRow struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Items int    `json:"items"`
	Open  int    `json:"open"`
}

// renamePrefix reports whether a rename works on prefixes ('session:*' 'worker:*').
func renamePrefix(from, to string) (bool, error) {
	fromStar, toStar := strings.HasSuffix(from, "*"), strings.HasSuffix(to, "*")
	switch {
	case from == "":
		return false, errs.New(errs.Usage, "give the assignee to rename: atask assignees rename <from> <to>", "nothing to rename from: %q", from)
	case to == "":
		return false, errs.New(errs.Usage, `to clear the assignee of one item: atask edit <n> -a ""`, "assignees rename does not clear assignees: give a name to rename to")
	case fromStar != toStar:
		return false, errs.New(errs.Usage, "to rename by prefix, end both with *: atask assignees rename 'session:*' 'worker:*'",
			"%q and %q: either both end with * (rename by prefix) or neither does", from, to)
	case from == to:
		return false, errs.New(errs.Usage, "give two different names", "nothing to rename: %q to itself", from)
	}
	return fromStar, nil
}

// renamed is the new name of assignee, and whether the rename touches it.
func renamed(from, to string, prefix bool, assignee string) (string, bool) {
	switch {
	case assignee == "":
		return "", false
	case !prefix:
		return to, assignee == from
	}
	head := strings.TrimSuffix(from, "*")
	if !strings.HasPrefix(assignee, head) {
		return "", false
	}
	return strings.TrimSuffix(to, "*") + strings.TrimPrefix(assignee, head), true
}

// PlanRename finds what renaming from to to changes on every item (finished
// ones too). It returns an error with exit code 1 when the arguments are
// wrong, or when [assignees] would not allow a new name.
func PlanRename(ctx context.Context, st *store.Store, cfg config.Config, from, to string) (Rename, error) {
	var res Rename
	err := st.Read(ctx, func(tx *store.Tx) error {
		var err error
		res, err = renameIn(tx, cfg, from, to, false)
		return err
	})
	return res, err
}

// RenameAssignee gives every item assigned to from (by prefix, when both end
// with *) the new name, in one transaction. updated_at is kept and no comment
// is written. The role needs what labels merge --apply needs (CheckRenameAssignees).
func (s *Service) RenameAssignee(ctx context.Context, from, to string) (Rename, error) {
	// Wrong arguments are a usage error before the policy and the daily copy.
	if _, err := renamePrefix(from, to); err != nil {
		return Rename{}, err
	}
	if err := CheckRenameAssignees(s.Config, s.Actor); err != nil {
		return Rename{}, err
	}
	if s.BeforeWrite != nil {
		s.BeforeWrite(s.Now())
	}
	var res Rename
	err := s.Store.Write(ctx, func(tx *store.Tx) error {
		var err error
		res, err = renameIn(tx, s.Config, from, to, true)
		return err
	})
	return res, err
}

func renameIn(tx *store.Tx, cfg config.Config, from, to string, apply bool) (Rename, error) {
	res := Rename{From: from, To: to, Names: []RenameRow{}}
	prefix, err := renamePrefix(from, to)
	if err != nil {
		return res, err
	}
	items, err := tx.List(store.Filter{ByID: true})
	if err != nil {
		return res, err
	}
	rows := map[string]*RenameRow{}
	type change struct {
		id int64
		to string
	}
	var changes []change
	for _, it := range items {
		next, ok := renamed(from, to, prefix, it.Assignee)
		if !ok || next == it.Assignee {
			continue
		}
		r := rows[it.Assignee]
		if r == nil {
			r = &RenameRow{From: it.Assignee, To: next}
			rows[it.Assignee] = r
		}
		r.Items++
		res.Items++
		if !Closed(it.Status) {
			r.Open++
			res.Open++
		}
		changes = append(changes, change{it.ID, next})
	}
	for _, r := range rows {
		res.Names = append(res.Names, *r)
	}
	sort.Slice(res.Names, func(i, j int) bool { return res.Names[i].From < res.Names[j].From })
	var refused []string
	for _, r := range res.Names {
		if r.To == "" {
			return res, errs.New(errs.Usage, `to clear assignees use atask edit <n> -a ""; nothing was written`,
				"renaming %q would leave its items without an assignee", r.From)
		}
		if err := checkAssigneeText(r.To); err != nil {
			return res, err
		}
		if !cfg.JudgeAssignee(r.To).Allowed {
			refused = append(refused, r.To)
		}
	}
	if len(refused) > 0 {
		return res, errs.New(errs.Usage,
			fmt.Sprintf("allowed: %s (atask assignees); nothing was written", strings.Join(cfg.Assignees.AllowedNames(), ", ")),
			"[assignees] does not allow the new name(s): %s", strings.Join(refused, ", "))
	}
	if apply {
		for _, c := range changes {
			if err := tx.SetAssignee(c.id, c.to); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}
