package item

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

// Kinds of timeline rows.
const (
	RowItem    = "item"    // an item was made
	RowComment = "comment" // a comment was written
	RowClosed  = "closed"  // an item was closed without a note
	RowGap     = "gap"     // a quiet stretch between two rows
)

const (
	// GapAfter is the shortest quiet stretch that becomes a gap row.
	GapAfter = 10 * time.Minute
	// MaxItemBody and MaxCommentBody are how many characters of a
	// description and of a comment a row carries.
	MaxItemBody    = 600
	MaxCommentBody = 1000
)

// TimelineRow is one row of a thread's timeline. Which fields are set
// depends on Type.
type TimelineRow struct {
	Type string `json:"type"`
	At   string `json:"at"`
	// item, comment, closed
	ItemID int64 `json:"item_id,omitempty"`
	// item
	Item *BoardItem `json:"item,omitempty"`
	Kind string     `json:"kind,omitempty"`
	// item, comment
	Body string `json:"body,omitempty"`
	// comment
	Author string `json:"author,omitempty"`
	Closes bool   `json:"closes,omitempty"` // the note the item was closed with
	// gap
	To      string `json:"to,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Wait    bool   `json:"wait,omitempty"` // an item waited for an answer or a check
	Turn    string `json:"turn,omitempty"`
	Person  bool   `json:"person,omitempty"`
}

// Timeline is one thread: its summary and what happened in it, oldest first.
type Timeline struct {
	Summary ThreadSummary `json:"summary"`
	Rows    []TimelineRow `json:"rows"`
}

// head is the first n characters of s, never cutting one in two.
func head(s string, n int) string {
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}

// parseAt reads a stored time.
func parseAt(s string) (time.Time, bool) {
	for _, layout := range []string{TimeLayout, time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// compareAt orders two stored times; times it cannot read compare as text.
func compareAt(a, b string) int {
	ta, okA := parseAt(a)
	tb, okB := parseAt(b)
	if okA && okB {
		return ta.Compare(tb)
	}
	return strings.Compare(a, b)
}

// closedWith reports whether the comment is the note its item was closed
// with (atask done -m writes both at the same time).
func closedWith(it *store.Item, c store.Comment) bool {
	return it != nil && it.ClosedAt != nil && *it.ClosedAt == c.CreatedAt
}

// closedQuietly reports whether the item needs a row of its own for being
// closed: it was closed after it was made, without a note.
func closedQuietly(it store.Item, noted map[int64]bool) bool {
	return it.ClosedAt != nil && *it.ClosedAt != it.CreatedAt && !noted[it.ID]
}

// entry is a row with what orders it: time, item number, then the item
// before its comments before its closing, comments by number.
type entry struct {
	row  TimelineRow
	id   int64
	rank int
	sub  int64
}

func (a entry) less(b entry) bool {
	if c := compareAt(a.row.At, b.row.At); c != 0 {
		return c < 0
	}
	if a.id != b.id {
		return a.id < b.id
	}
	if a.rank != b.rank {
		return a.rank < b.rank
	}
	return a.sub < b.sub
}

type waitSpan struct {
	from, to time.Time
	it       *store.Item
}

// waitSpans are the stretches in which an item waited for an answer or a
// check: from when it was made until it was closed (or now). Items waiting or
// in review now have one, and so have posts whose preset waits.
func waitSpans(cfg config.Config, items []store.Item, now time.Time) []waitSpan {
	var out []waitSpan
	for i := range items {
		it := &items[i]
		awaits := it.Status == config.StatusWaiting || it.Status == config.StatusReview
		for _, p := range cfg.Post {
			if p.Awaits() && it.HasLabel(p.Name) {
				awaits = true
			}
		}
		if !awaits {
			continue
		}
		from, ok := parseAt(it.CreatedAt)
		if !ok {
			continue
		}
		to := now
		if it.ClosedAt != nil {
			if to, ok = parseAt(*it.ClosedAt); !ok {
				continue
			}
		}
		out = append(out, waitSpan{from: from, to: to, it: it})
	}
	return out
}

// BuildTimeline lays out one thread from its items, their comments and the
// time now. It reads nothing.
//
// Each item is a row when it was made, each comment a row, and an item
// closed without a note a row when it was closed. Between two rows ten
// minutes or more apart there is a gap row, and one from the last row until
// now while the thread is not closed. A gap is a wait when its middle falls
// in a wait span (the newest item's, when several): whose turn it was is that
// item's assignee now, since atask does not record when the assignee changed.
// Any other gap is the turn of whoever has the item of work.
func BuildTimeline(cfg config.Config, name string, items []store.Item, comments []store.Comment, now time.Time) Timeline {
	summary := SummarizeThread(cfg, name, items)
	byID := map[int64]*store.Item{}
	var entries []entry
	for i := range items {
		it := &items[i]
		byID[it.ID] = it
		b := NewBoardItem(*it)
		entries = append(entries, entry{id: it.ID, row: TimelineRow{Type: RowItem, At: it.CreatedAt, ItemID: it.ID, Item: &b,
			Kind: PostKind(cfg, *it), Body: head(it.Body, MaxItemBody)}})
	}
	noted := map[int64]bool{}
	for _, c := range comments {
		it := byID[c.ItemID]
		if it == nil {
			continue
		}
		closes := closedWith(it, c)
		noted[it.ID] = noted[it.ID] || closes
		entries = append(entries, entry{id: it.ID, rank: 1, sub: c.ID, row: TimelineRow{Type: RowComment, At: c.CreatedAt,
			ItemID: it.ID, Author: c.Author, Body: head(c.Body, MaxCommentBody), Closes: closes}})
	}
	for _, it := range items {
		if closedQuietly(it, noted) {
			entries = append(entries, entry{id: it.ID, rank: 2, row: TimelineRow{Type: RowClosed, At: *it.ClosedAt, ItemID: it.ID}})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].less(entries[j]) })

	spans := waitSpans(cfg, items, now)
	workTurn := ""
	if summary.Work != nil {
		workTurn = summary.Work.Assignee
	}
	rows := []TimelineRow{}
	gap := func(from, to string) {
		a, okA := parseAt(from)
		b, okB := parseAt(to)
		if !okA || !okB || b.Sub(a) < GapAfter {
			return
		}
		mid := a.Add(b.Sub(a) / 2)
		var in *store.Item
		for _, s := range spans {
			if !mid.Before(s.from) && !mid.After(s.to) && (in == nil || s.it.ID > in.ID) {
				in = s.it
			}
		}
		g := TimelineRow{Type: RowGap, At: from, To: to, Minutes: int(b.Sub(a) / time.Minute), Turn: workTurn}
		if in != nil {
			g.Wait, g.Turn = true, in.Assignee
		}
		g.Person = cfg.IsPerson(g.Turn)
		rows = append(rows, g)
	}
	for i, e := range entries {
		if i > 0 {
			gap(entries[i-1].row.At, e.row.At)
		}
		rows = append(rows, e.row)
	}
	if n := len(entries); n > 0 && summary.State != ThreadClosed {
		gap(entries[n-1].row.At, now.Format(TimeLayout))
	}
	return Timeline{Summary: summary, Rows: rows}
}

// LoadTimeline reads one thread's items and comments and lays them out.
func LoadTimeline(ctx context.Context, st *store.Store, cfg config.Config, name string, now time.Time) (Timeline, error) {
	items, err := st.List(ctx, store.Filter{Thread: &name, ByID: true})
	if err != nil {
		return Timeline{}, err
	}
	if name == "" || len(items) == 0 {
		return Timeline{}, errs.New(errs.NotFound, "atask ls --thread <name> --all shows a thread", "no items in thread %q", name)
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	comments, err := st.CommentsOf(ctx, ids)
	if err != nil {
		return Timeline{}, err
	}
	return BuildTimeline(cfg, name, items, comments, now), nil
}
