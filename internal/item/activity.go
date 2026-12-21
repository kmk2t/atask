package item

import (
	"context"
	"sort"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

// Kinds of activity events.
const (
	EventNew     = "new"     // an item was made
	EventComment = "comment" // a comment was written
	EventClosed  = "closed"  // an item was closed without a note
)

// MaxEventBody is how many characters of a comment an event carries.
const MaxEventBody = 300

// ActivityEvent is one thing that happened on a day.
type ActivityEvent struct {
	At     string    `json:"at"`
	Type   string    `json:"type"`
	Item   BoardItem `json:"item"`
	Kind   string    `json:"kind"` // the post preset of the item, or ""
	Author string    `json:"author,omitempty"`
	Body   string    `json:"body,omitempty"`
	Closes bool      `json:"closes,omitempty"`

	rank int
	sub  int64
}

// Activity is one day: its events (newest first, cut to a limit), how many
// there were before the cut, and the latest earlier day with any.
type Activity struct {
	Day    string          `json:"day"`
	Prev   string          `json:"prev"`
	Total  int             `json:"total"`
	Events []ActivityEvent `json:"events"`
}

// ValidDay reports whether s is a day, yyyy-MM-dd.
func ValidDay(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func onDay(t, day string) bool { return len(t) >= len(day) && t[:len(day)] == day }

// DayEvents lists what happened on the day (yyyy-MM-dd, the first 10
// characters of the stored times), newest first: items made, comments
// written and items closed without a note. It reads nothing; items must
// include those the comments belong to.
func DayEvents(cfg config.Config, day string, items []store.Item, comments []store.Comment) []ActivityEvent {
	byID := map[int64]*store.Item{}
	for i := range items {
		byID[items[i].ID] = &items[i]
	}
	out := []ActivityEvent{}
	noted := map[int64]bool{}
	for _, c := range comments {
		it := byID[c.ItemID]
		if it == nil || !onDay(c.CreatedAt, day) {
			continue
		}
		closes := closedWith(it, c)
		noted[it.ID] = noted[it.ID] || closes
		out = append(out, ActivityEvent{At: c.CreatedAt, Type: EventComment, Item: NewBoardItem(*it), Kind: PostKind(cfg, *it),
			Author: c.Author, Body: head(c.Body, MaxEventBody), Closes: closes, rank: 1, sub: c.ID})
	}
	for _, it := range items {
		if onDay(it.CreatedAt, day) {
			out = append(out, ActivityEvent{At: it.CreatedAt, Type: EventNew, Item: NewBoardItem(it), Kind: PostKind(cfg, it)})
		}
		if closedQuietly(it, noted) && onDay(*it.ClosedAt, day) {
			out = append(out, ActivityEvent{At: *it.ClosedAt, Type: EventClosed, Item: NewBoardItem(it), Kind: PostKind(cfg, it), rank: 2})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if c := compareAt(a.At, b.At); c != 0 {
			return c > 0
		}
		if a.Item.ID != b.Item.ID {
			return a.Item.ID > b.Item.ID
		}
		if a.rank != b.rank {
			return a.rank > b.rank
		}
		return a.sub > b.sub
	})
	return out
}

// LoadActivity reads one day and keeps the newest limit events.
func LoadActivity(ctx context.Context, st *store.Store, cfg config.Config, day string, limit int) (Activity, error) {
	items, comments, err := st.Day(ctx, day)
	if err != nil {
		return Activity{}, err
	}
	prev, err := st.DayBefore(ctx, day)
	if err != nil {
		return Activity{}, err
	}
	events := DayEvents(cfg, day, items, comments)
	a := Activity{Day: day, Prev: prev, Total: len(events), Events: events}
	if len(events) > limit {
		a.Events = events[:limit]
	}
	return a, nil
}
