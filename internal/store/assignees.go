package store

import "context"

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
