package item

import (
	"context"
	"sort"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

// Thread states: whose turn the thread is, as far as its items tell.
const (
	ThreadWaiting = "waiting" // its newest item waits for an answer or a check
	ThreadWorking = "working" // someone has an unfinished item of work in hand
	ThreadClosed  = "closed"  // neither
)

// MaxThreadPosts is how many of a thread's posts a summary carries (the last ones).
const MaxThreadPosts = 12

// ThreadSummary is one thread as the page shows it: its state, whose turn it
// is and since when, the item of work and the posts.
type ThreadSummary struct {
	Thread    string       `json:"thread"`
	State     string       `json:"state"`
	Turn      string       `json:"turn"`
	Person    bool         `json:"person"`
	Since     string       `json:"since"`
	UpdatedAt string       `json:"updated_at"`
	Work      *BoardItem   `json:"work"`
	Awaiting  *BoardItem   `json:"awaiting"`
	Posts     []ThreadPost `json:"posts"`
}

// ThreadPost is an item made by atask post: Kind is the preset name.
type ThreadPost struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Assignee  string `json:"assignee"`
	CreatedAt string `json:"created_at"`
}

func unfinished(status string) bool {
	return status == config.StatusOpen || status == config.StatusWaiting || status == config.StatusReview
}

// PostKind is the first [post] preset name the item carries, or "".
func PostKind(cfg config.Config, it store.Item) string {
	for _, p := range cfg.Post {
		if it.HasLabel(p.Name) {
			return p.Name
		}
	}
	return ""
}

// SummarizeThread decides the state of one thread from its items, in number
// order. It reads nothing.
func SummarizeThread(cfg config.Config, name string, items []store.Item) ThreadSummary {
	s := ThreadSummary{Thread: name, State: ThreadClosed, Posts: []ThreadPost{}}
	var last, awaiting, working, work, newestWork *store.Item
	for i := range items {
		it := &items[i]
		if it.UpdatedAt > s.UpdatedAt {
			s.UpdatedAt = it.UpdatedAt
		}
		if last == nil || it.ID > last.ID {
			last = it
		}
		keep := it.HasLabel(config.KeepLabel)
		if !keep && (awaiting == nil || it.ID > awaiting.ID) {
			awaiting = it
		}
		if kind := PostKind(cfg, *it); kind != "" {
			s.Posts = append(s.Posts, ThreadPost{ID: it.ID, Kind: kind, Status: it.Status, Assignee: it.Assignee, CreatedAt: it.CreatedAt})
			continue
		}
		if keep {
			continue
		}
		if unfinished(it.Status) {
			if it.Assignee != "" && (working == nil || it.ID > working.ID) {
				working = it
			}
			if work == nil || it.ID > work.ID {
				work = it
			}
		}
		if newestWork == nil || it.ID > newestWork.ID {
			newestWork = it
		}
	}
	sort.Slice(s.Posts, func(i, j int) bool { return s.Posts[i].ID < s.Posts[j].ID })
	if n := len(s.Posts); n > MaxThreadPosts {
		s.Posts = s.Posts[n-MaxThreadPosts:]
	}
	if work == nil {
		work = newestWork
	}
	if work != nil {
		b := NewBoardItem(*work)
		s.Work = &b
	}
	switch {
	case awaiting != nil && (awaiting.Status == config.StatusWaiting || awaiting.Status == config.StatusReview):
		b := NewBoardItem(*awaiting)
		s.State, s.Turn, s.Since, s.Awaiting = ThreadWaiting, awaiting.Assignee, awaiting.UpdatedAt, &b
	case working != nil:
		s.State, s.Turn, s.Since = ThreadWorking, working.Assignee, last.CreatedAt
	default:
		s.Since = s.UpdatedAt
	}
	s.Person = cfg.IsPerson(s.Turn)
	return s
}

func threadRank(s ThreadSummary) int {
	switch {
	case s.State == ThreadWaiting && s.Person:
		return 0
	case s.State == ThreadWaiting:
		return 1
	case s.State == ThreadWorking:
		return 2
	}
	return 3
}

// LoadThreads reads the threads worth showing and summarizes each: those
// with an item waiting or in review, with an open item that is not a post,
// or (when since is given) with an item updated at or after since. Threads
// whose turn is a person's come first, then the other waiting ones, the
// working ones and the closed ones; the most recently updated first within.
func LoadThreads(ctx context.Context, st *store.Store, cfg config.Config, since string) ([]ThreadSummary, error) {
	names := map[string]bool{}
	open, err := st.List(ctx, store.Filter{Statuses: []string{config.StatusOpen, config.StatusWaiting, config.StatusReview}})
	if err != nil {
		return nil, err
	}
	for _, it := range open {
		if it.Status != config.StatusOpen || PostKind(cfg, it) == "" {
			names[it.Thread] = true
		}
	}
	if since != "" {
		recent, err := st.List(ctx, store.Filter{Since: since})
		if err != nil {
			return nil, err
		}
		for _, it := range recent {
			names[it.Thread] = true
		}
	}
	delete(names, "")
	out := []ThreadSummary{}
	if len(names) == 0 {
		return out, nil
	}
	f := store.Filter{ByID: true}
	for n := range names {
		f.Threads = append(f.Threads, n)
	}
	all, err := st.List(ctx, f)
	if err != nil {
		return nil, err
	}
	byThread := map[string][]store.Item{}
	for _, it := range all {
		byThread[it.Thread] = append(byThread[it.Thread], it)
	}
	for name, items := range byThread {
		out = append(out, SummarizeThread(cfg, name, items))
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ra, rb := threadRank(a), threadRank(b); ra != rb {
			return ra < rb
		}
		if a.UpdatedAt != b.UpdatedAt {
			return a.UpdatedAt > b.UpdatedAt
		}
		return a.Thread < b.Thread
	})
	return out, nil
}
