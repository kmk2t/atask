package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// LabelName is one row of label_names: a label registered in a group of
// [labels.groups] with a description.
type LabelName struct {
	Name      string `json:"name"`
	Group     string `json:"group"`
	Desc      string `json:"desc"`
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at"`
}

func labelNames(ctx context.Context, q querier) ([]LabelName, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, grp, desc, created_by, created_at FROM label_names ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabelName{}
	for rows.Next() {
		var l LabelName
		if err := rows.Scan(&l.Name, &l.Group, &l.Desc, &l.CreatedBy, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LabelNames returns the registered labels, by name.
func (s *Store) LabelNames(ctx context.Context) ([]LabelName, error) { return labelNames(ctx, s.db) }

func (t *Tx) LabelNames() ([]LabelName, error) { return labelNames(t.ctx, t.conn) }

// LabelName returns one registered label, or ErrNotFound.
func (t *Tx) LabelName(name string) (LabelName, error) {
	var l LabelName
	err := t.queryRow(`SELECT name, grp, desc, created_by, created_at FROM label_names WHERE name = ?`, name).
		Scan(&l.Name, &l.Group, &l.Desc, &l.CreatedBy, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// PutLabelName registers a label, or changes the description of one.
func (t *Tx) PutLabelName(l LabelName) error {
	_, err := t.exec(`INSERT INTO label_names (name, grp, desc, created_by, created_at) VALUES (?,?,?,?,?)
 ON CONFLICT (name) DO UPDATE SET grp = excluded.grp, desc = excluded.desc`,
		l.Name, l.Group, l.Desc, l.CreatedBy, l.CreatedAt)
	return err
}

func (t *Tx) DeleteLabelName(name string) error {
	_, err := t.exec(`DELETE FROM label_names WHERE name = ?`, name)
	return err
}

type LabelUse struct {
	Open     int // items that are not done or cancelled
	All      int
	LastUsed string // the latest updated_at of those items
}

func (s *Store) LabelUses(ctx context.Context) (map[string]LabelUse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT labels, status, updated_at FROM items WHERE labels <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]LabelUse{}
	for rows.Next() {
		var labels, status, updated string
		if err := rows.Scan(&labels, &status, &updated); err != nil {
			return nil, err
		}
		for _, l := range strings.Split(labels, "\n") {
			u := out[l]
			u.All++
			if status != "done" && status != "cancelled" {
				u.Open++
			}
			u.LastUsed = max(u.LastUsed, updated)
			out[l] = u
		}
	}
	return out, rows.Err()
}

// AssigneeUse is how many items have one assignee.
type AssigneeUse struct {
	Open int `json:"open"` // items that are not done or cancelled
	All  int `json:"all"`
}

// AssigneeUses counts the items of every assignee ("" is no assignee).
func (s *Store) AssigneeUses(ctx context.Context) (map[string]AssigneeUse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT assignee, status FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AssigneeUse{}
	for rows.Next() {
		var assignee, status string
		if err := rows.Scan(&assignee, &status); err != nil {
			return nil, err
		}
		u := out[assignee]
		u.All++
		if status != "done" && status != "cancelled" {
			u.Open++
		}
		out[assignee] = u
	}
	return out, rows.Err()
}

// SetAssignee writes the assignee of one item and nothing else: updated_at stays.
func (t *Tx) SetAssignee(id int64, assignee string) error {
	_, err := t.exec(`UPDATE items SET assignee = ? WHERE id = ?`, assignee, id)
	return err
}

// SetLabels writes the labels of one item and nothing else: updated_at stays.
// labels must be sorted and unique.
func (t *Tx) SetLabels(id int64, labels []string) error {
	_, err := t.exec(`UPDATE items SET labels = ? WHERE id = ?`, strings.Join(labels, "\n"), id)
	return err
}
