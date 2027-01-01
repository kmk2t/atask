package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Link is a web address on an item, with an optional short name.
type Link struct {
	URL  string `json:"url"` // has no white space
	Name string `json:"name"`
}

// String is the stored form, which tsv prints too: the URL, then a space and
// the name if there is one.
func (l Link) String() string {
	if l.Name == "" {
		return l.URL
	}
	return l.URL + " " + l.Name
}

// JoinLinks writes links one per line.
func JoinLinks(links []Link) string {
	lines := make([]string, len(links))
	for i, l := range links {
		lines[i] = l.String()
	}
	return strings.Join(lines, "\n")
}

func splitLinks(text string) []Link {
	out := []Link{}
	if text == "" {
		return out
	}
	for _, line := range strings.Split(text, "\n") {
		url, name, _ := strings.Cut(line, " ")
		out = append(out, Link{URL: url, Name: name})
	}
	return out
}

// Item is one row of items. Labels are sorted and unique; links are in the
// order they were added, one per URL.
type Item struct {
	ID        int64    `json:"id"`
	Status    string   `json:"status"`
	Priority  int      `json:"priority"` // 0: none
	Title     string   `json:"title"`
	Assignee  string   `json:"assignee"`
	Labels    []string `json:"labels"`
	Thread    string   `json:"thread"`
	Due       string   `json:"due"` // yyyy-MM-dd, or ""
	Links     []Link   `json:"links"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	ClosedAt  *string  `json:"closed_at"`
	Body      string   `json:"body"`
	Report    string   `json:"report"`
}

// HasLabel reports whether the item carries the label.
func (it Item) HasLabel(l string) bool {
	for _, v := range it.Labels {
		if v == l {
			return true
		}
	}
	return false
}

// Comment is one row of comments.
type Comment struct {
	ID        int64  `json:"id"`
	ItemID    int64  `json:"-"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// Filter selects items. Zero values do not filter.
type Filter struct {
	Statuses    []string // any of these
	Assignee    *string  // exactly this assignee ("" selects items without one)
	Labels      []string // every one of these labels
	Thread      *string  // exactly this thread
	Threads     []string // any of these threads (empty: any thread)
	Since       string   // updated at or after this time (a prefix such as yyyy-MM-dd works)
	ClosedSince string
	Grep        string // in the title, the body, the report or the links, ignoring ASCII case
	DueBy       string // has a due date, on or before this day (yyyy-MM-dd)
	ByID        bool   // order by number; default: priority, then the most recently updated
	ByDue       bool   // the earliest due date first, items without one last; goes before ByID
}

const itemCols = `id, title, body, status, assignee, priority, labels, thread, created_at, updated_at, closed_at, report, due, links`

// hasLabel is a condition on the labels column with one bind parameter.
const hasLabel = `instr(char(10) || labels || char(10), char(10) || ? || char(10)) > 0`

type scanner interface{ Scan(dest ...any) error }

func scanItem(row scanner) (Item, error) {
	var it Item
	var labels, links string
	var closed sql.NullString
	err := row.Scan(&it.ID, &it.Title, &it.Body, &it.Status, &it.Assignee, &it.Priority, &labels, &it.Thread,
		&it.CreatedAt, &it.UpdatedAt, &closed, &it.Report, &it.Due, &links)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrNotFound
	}
	it.Labels = []string{}
	if labels != "" {
		it.Labels = strings.Split(labels, "\n")
	}
	it.Links = splitLinks(links)
	if closed.Valid {
		it.ClosedAt = &closed.String
	}
	return it, err
}

func getItem(ctx context.Context, q querier, id int64) (Item, error) {
	return scanItem(q.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE id = ?`, id))
}

func listItems(ctx context.Context, q querier, f Filter) ([]Item, error) {
	var where []string
	var args []any
	if len(f.Statuses) > 0 {
		where = append(where, "status IN ("+strings.TrimSuffix(strings.Repeat("?,", len(f.Statuses)), ",")+")")
		for _, s := range f.Statuses {
			args = append(args, s)
		}
	}
	if f.Assignee != nil {
		where = append(where, "assignee = ?")
		args = append(args, *f.Assignee)
	}
	for _, l := range f.Labels {
		where = append(where, hasLabel)
		args = append(args, l)
	}
	if f.Thread != nil {
		where = append(where, "thread = ?")
		args = append(args, *f.Thread)
	}
	if len(f.Threads) > 0 {
		where = append(where, "thread IN ("+strings.TrimSuffix(strings.Repeat("?,", len(f.Threads)), ",")+")")
		for _, t := range f.Threads {
			args = append(args, t)
		}
	}
	if f.Since != "" {
		where = append(where, "updated_at >= ?")
		args = append(args, f.Since)
	}
	if f.ClosedSince != "" {
		where = append(where, "closed_at >= ?")
		args = append(args, f.ClosedSince)
	}
	if f.Grep != "" {
		where = append(where, "(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0"+
			" OR instr(lower(report), lower(?)) > 0 OR instr(lower(links), lower(?)) > 0)")
		args = append(args, f.Grep, f.Grep, f.Grep, f.Grep)
	}
	if f.DueBy != "" {
		where = append(where, "due <> '' AND due <= ?")
		args = append(args, f.DueBy)
	}
	query := `SELECT ` + itemCols + ` FROM items`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	const byPriority = "(priority = 0), priority, updated_at DESC, id DESC"
	switch {
	case f.ByDue:
		query += " ORDER BY (due = ''), due, " + byPriority
	case f.ByID:
		query += " ORDER BY id"
	default:
		query += " ORDER BY " + byPriority
	}
	return queryItems(ctx, q, query, args...)
}

func queryItems(ctx context.Context, q querier, query string, args ...any) ([]Item, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Item returns one item, or ErrNotFound.
func (s *Store) Item(ctx context.Context, id int64) (Item, error) { return getItem(ctx, s.db, id) }

// List returns the items the filter selects.
func (s *Store) List(ctx context.Context, f Filter) ([]Item, error) { return listItems(ctx, s.db, f) }

const commentCols = `id, item_id, author, body, created_at`

func (s *Store) queryComments(ctx context.Context, query string, args ...any) ([]Comment, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.ItemID, &c.Author, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Comments returns the comments of an item, oldest first.
func (s *Store) Comments(ctx context.Context, itemID int64) ([]Comment, error) {
	return s.queryComments(ctx, `SELECT `+commentCols+` FROM comments WHERE item_id = ? ORDER BY id`, itemID)
}

// maxIDsPerQuery keeps an IN (...) list well under SQLite's limit on bound
// parameters.
const maxIDsPerQuery = 500

// CommentsOf returns the comments of the items, by item number and then
// oldest first.
func (s *Store) CommentsOf(ctx context.Context, itemIDs []int64) ([]Comment, error) {
	out := []Comment{}
	for start := 0; start < len(itemIDs); start += maxIDsPerQuery {
		ids := itemIDs[start:min(start+maxIDsPerQuery, len(itemIDs))]
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = id
		}
		cs, err := s.queryComments(ctx, `SELECT `+commentCols+` FROM comments WHERE item_id IN (`+
			strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`) ORDER BY item_id, id`, args...)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
	}
	return out, nil
}

// Day is what happened on one day: the items made or closed that day or
// commented on that day (by number), and that day's comments (oldest first).
// A day is the first 10 characters of the stored times (yyyy-MM-dd), so each
// time counts on the day of the machine that wrote it.
func (s *Store) Day(ctx context.Context, day string) ([]Item, []Comment, error) {
	items, err := queryItems(ctx, s.db, `SELECT `+itemCols+` FROM items WHERE substr(created_at, 1, 10) = ?
 OR substr(closed_at, 1, 10) = ? OR id IN (SELECT item_id FROM comments WHERE substr(created_at, 1, 10) = ?) ORDER BY id`,
		day, day, day)
	if err != nil {
		return nil, nil, err
	}
	comments, err := s.queryComments(ctx,
		`SELECT `+commentCols+` FROM comments WHERE substr(created_at, 1, 10) = ? ORDER BY id`, day)
	return items, comments, err
}

// DayBefore returns the latest day before day on which an item was made or
// closed or a comment was written, or "" when there is none.
func (s *Store) DayBefore(ctx context.Context, day string) (string, error) {
	var d sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT MAX(d) FROM (
 SELECT MAX(substr(created_at, 1, 10)) AS d FROM items WHERE substr(created_at, 1, 10) < ?
 UNION ALL SELECT MAX(substr(closed_at, 1, 10)) FROM items WHERE substr(closed_at, 1, 10) < ?
 UNION ALL SELECT MAX(substr(created_at, 1, 10)) FROM comments WHERE substr(created_at, 1, 10) < ?)`,
		day, day, day).Scan(&d)
	return d.String, err
}

// Item returns one item inside the transaction, or ErrNotFound.
func (t *Tx) Item(id int64) (Item, error) { return getItem(t.ctx, t.conn, id) }

// List returns the items the filter selects, inside the transaction.
func (t *Tx) List(f Filter) ([]Item, error) { return listItems(t.ctx, t.conn, f) }

// InsertItem adds an item and returns its number. A non-zero ID is kept.
func (t *Tx) InsertItem(it Item) (int64, error) {
	var id any
	if it.ID != 0 {
		id = it.ID
	}
	res, err := t.exec(`INSERT INTO items (`+itemCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, it.Title, it.Body, it.Status, it.Assignee, it.Priority, strings.Join(it.Labels, "\n"), it.Thread,
		it.CreatedAt, it.UpdatedAt, it.ClosedAt, it.Report, it.Due, JoinLinks(it.Links))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateItem writes every column of the item except its number and created_at.
func (t *Tx) UpdateItem(it Item) error {
	_, err := t.exec(`UPDATE items SET title = ?, body = ?, status = ?, assignee = ?, priority = ?, labels = ?,
 thread = ?, updated_at = ?, closed_at = ?, report = ?, due = ?, links = ? WHERE id = ?`,
		it.Title, it.Body, it.Status, it.Assignee, it.Priority, strings.Join(it.Labels, "\n"), it.Thread,
		it.UpdatedAt, it.ClosedAt, it.Report, it.Due, JoinLinks(it.Links), it.ID)
	return err
}

// InsertComment adds a comment and returns its ID.
func (t *Tx) InsertComment(c Comment) (int64, error) {
	res, err := t.exec(`INSERT INTO comments (item_id, author, body, created_at) VALUES (?,?,?,?)`,
		c.ItemID, c.Author, c.Body, c.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Read-only queries for session managers that poll every few seconds. Each
// is one small SELECT.

// LastItem returns the item with the highest number in a thread, leaving out
// items that carry the label except. It returns ErrNotFound when there is none.
func (s *Store) LastItem(ctx context.Context, thread, except string) (Item, error) {
	return scanItem(s.db.QueryRowContext(ctx,
		`SELECT `+itemCols+` FROM items WHERE thread = ? AND NOT (`+hasLabel+`) ORDER BY id DESC LIMIT 1`,
		thread, except))
}

// ThreadCount is a number of items in one thread.
type ThreadCount struct {
	Thread string `json:"thread"`
	Count  int    `json:"count"`
}

// LabelCounts returns, for every thread (ordered by name), how many of its
// items carry at least one of the labels, whatever their status. Threads
// with none are listed with 0.
func (s *Store) LabelCounts(ctx context.Context, labels []string) ([]ThreadCount, error) {
	cond := "0"
	args := make([]any, len(labels))
	if len(labels) > 0 {
		cond = strings.TrimSuffix(strings.Repeat(hasLabel+" OR ", len(labels)), " OR ")
		for i, l := range labels {
			args[i] = l
		}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT thread, SUM(CASE WHEN `+cond+` THEN 1 ELSE 0 END) FROM items WHERE thread <> '' GROUP BY thread ORDER BY thread`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ThreadCount{}
	for rows.Next() {
		var tc ThreadCount
		if err := rows.Scan(&tc.Thread, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// StatusCount returns how many items of a thread have one of the statuses,
// and whether the thread has any item at all.
func (s *Store) StatusCount(ctx context.Context, thread string, statuses ...string) (n int, exists bool, err error) {
	if thread == "" {
		return 0, false, nil
	}
	args := []any{}
	for _, st := range statuses {
		args = append(args, st)
	}
	args = append(args, thread)
	var total int
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(status IN (`+strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")+`)), 0)
 FROM items WHERE thread = ?`, args...).Scan(&total, &n)
	return n, total > 0, err
}
