package item

import (
	"context"
	"sort"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

// MatrixTally is a count of items: by status, those that wait for a person
// (open, waiting or review with an assignee of kind person) and those closed
// since the day asked for.
type MatrixTally struct {
	Counts map[string]int `json:"counts"`
	People int            `json:"people"`
	Closed int            `json:"closed"`
}

// MatrixRow is one label of the group.
type MatrixRow struct {
	Label string `json:"label"`
	Desc  string `json:"desc"`
	MatrixTally
	UpdatedAt string `json:"updated_at"`
}

// Matrix is the unfinished items counted by label (of one label group) and
// status.
type Matrix struct {
	// Group is the label group the rows are of; empty when [labels] has no
	// group (the rows are then the labels in use that atask itself does not
	// use).
	Group  string   `json:"group"`
	Groups []string `json:"groups"`
	// Statuses are the columns: waiting, review, open, then the parked ones
	// in the order of config.toml.
	Statuses []string    `json:"statuses"`
	Rows     []MatrixRow `json:"rows"`
	// None counts the items with no label of the group. Totals counts every
	// item once, however many labels of the group it has.
	None   MatrixTally `json:"none"`
	Totals MatrixTally `json:"totals"`
}

func newTally() MatrixTally { return MatrixTally{Counts: map[string]int{}} }

func (t *MatrixTally) add(status string, person, closed bool) {
	switch {
	case closed:
		t.Closed++
		return
	case status == "":
		return
	}
	t.Counts[status]++
	if person {
		t.People++
	}
}

// matrixStatuses are the columns of the matrix, and the statuses the items
// of which are counted in them.
func matrixStatuses(cfg config.Config) []string {
	out := []string{config.StatusWaiting, config.StatusReview, config.StatusOpen}
	for _, s := range cfg.Statuses {
		if s.Parked() {
			out = append(out, s.Name)
		}
	}
	return out
}

// matrixLabels are the labels that make the rows of a group, with their
// descriptions: the labels of the group, or (group == "") every label in use
// except those atask uses (post, guard, keep) and the refused ones.
func matrixLabels(cfg config.Config, reg map[string]config.Registered, items []store.Item, group string) map[string]string {
	out := map[string]string{}
	if group != "" {
		for n := range reg {
			if info := cfg.JudgeLabel(n, reg); info.Kind == config.LabelGroupKind && info.Group == group {
				out[n] = info.Desc
			}
		}
		return out
	}
	for _, it := range items {
		for _, l := range it.Labels {
			if _, ok := out[l]; ok {
				continue
			}
			switch info := cfg.JudgeLabel(l, reg); info.Kind {
			case config.LabelPost, config.LabelGuard, config.LabelKeep, config.LabelDenied:
			default:
				out[l] = info.Desc
			}
		}
	}
	return out
}

// NewMatrix counts items by the labels of a label group and by status. It
// reads nothing: items are the unfinished and parked ones and the closed
// ones (done, cancelled), reg is the labels registered in groups (the
// database's label_names).
//
// An item with two labels of the group is counted in both rows and once in
// Totals. Closed counts the items closed (closed_at) at or after since, a
// time as atask ls --since takes it; without since it counts none.
func NewMatrix(cfg config.Config, reg map[string]config.Registered, items []store.Item, group, since string) (Matrix, error) {
	m := Matrix{Group: group, Groups: []string{}, Statuses: matrixStatuses(cfg), Rows: []MatrixRow{},
		None: newTally(), Totals: newTally()}
	if cfg.Labels != nil {
		m.Groups = append(m.Groups, cfg.Labels.GroupNames()...)
	}
	switch {
	case group == "" && len(m.Groups) > 0:
		m.Group = m.Groups[0]
	case group != "" && !contains(m.Groups, group):
		hint := "the config has no label group"
		if len(m.Groups) > 0 {
			hint = "the label groups: " + strings.Join(m.Groups, ", ")
		}
		return Matrix{}, errs.New(errs.Usage, hint, "no label group %q", group)
	}
	counted := map[string]bool{}
	for _, s := range m.Statuses {
		counted[s] = true
	}
	wanted := matrixLabels(cfg, reg, items, m.Group)
	rows := map[string]*MatrixRow{}
	for _, it := range items {
		closed := it.Status == config.StatusDone || it.Status == config.StatusCancelled
		switch {
		case closed:
			if since == "" || it.ClosedAt == nil || *it.ClosedAt < since {
				continue
			}
		case !counted[it.Status]:
			continue
		}
		person := !closed && unfinished(it.Status) && cfg.IsPerson(it.Assignee)
		status := it.Status
		if closed {
			status = ""
		}
		m.Totals.add(status, person, closed)
		hit := false
		for _, l := range it.Labels {
			desc, ok := wanted[l]
			if !ok {
				continue
			}
			hit = true
			r := rows[l]
			if r == nil {
				r = &MatrixRow{Label: l, Desc: desc, MatrixTally: newTally()}
				rows[l] = r
			}
			r.add(status, person, closed)
			if it.UpdatedAt > r.UpdatedAt {
				r.UpdatedAt = it.UpdatedAt
			}
		}
		if !hit {
			m.None.add(status, person, closed)
		}
	}
	for _, r := range rows {
		m.Rows = append(m.Rows, *r)
	}
	open := func(r MatrixRow) int {
		return r.Counts[config.StatusWaiting] + r.Counts[config.StatusReview] + r.Counts[config.StatusOpen]
	}
	sort.Slice(m.Rows, func(i, j int) bool {
		a, b := m.Rows[i], m.Rows[j]
		if a.People != b.People {
			return a.People > b.People
		}
		if oa, ob := open(a), open(b); oa != ob {
			return oa > ob
		}
		return a.Label < b.Label
	})
	return m, nil
}

// LoadMatrix reads the items of a matrix and counts them (see NewMatrix).
func LoadMatrix(ctx context.Context, st *store.Store, cfg config.Config, group, since string) (Matrix, error) {
	names, err := st.LabelNames(ctx)
	if err != nil {
		return Matrix{}, err
	}
	statuses := matrixStatuses(cfg)
	items, err := st.List(ctx, store.Filter{Statuses: statuses})
	if err != nil {
		return Matrix{}, err
	}
	if since != "" {
		// closed_at is never later than updated_at, so the items closed at or
		// after since are among those updated at or after it.
		closed, err := st.List(ctx, store.Filter{Statuses: []string{config.StatusDone, config.StatusCancelled}, Since: since})
		if err != nil {
			return Matrix{}, err
		}
		items = append(items, closed...)
	}
	return NewMatrix(cfg, Registry(names), items, group, since)
}
