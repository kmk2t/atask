package item

import (
	"context"
	"sort"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

// Board sections, by whose turn an unfinished item is.
const (
	SectionPeople   = "people"   // a person has to do or answer it
	SectionAnswers  = "answers"  // waiting or review, not with a person: an answer or a check
	SectionProgress = "progress" // open with an agent: in hand
)

// Board is the unfinished items by whose turn they are: what people have to
// do or answer, the answers and checks that are owed, and the work agents
// have in hand. Open items nobody has are nobody's turn yet, and parked ones
// are put aside; both are kept apart from the sections.
type Board struct {
	// People are the names and shapes of kind person in [assignees], in
	// file order (empty: every assignee counts as an agent).
	People      []string       `json:"people"`
	Sections    []BoardSection `json:"sections"`
	NotAssigned []BoardItem    `json:"not_assigned"`
	Parked      []StatusCount  `json:"parked"`
}

type BoardSection struct {
	Key    string       `json:"key"`
	Title  string       `json:"title"`
	Desc   string       `json:"desc"`
	Count  int          `json:"count"`
	Groups []BoardGroup `json:"groups"`
}

// BoardGroup is one assignee's items in a section ("" is nobody).
type BoardGroup struct {
	Assignee string      `json:"assignee"`
	Person   bool        `json:"person"`
	Allowed  bool        `json:"allowed"` // false: [assignees] does not allow the name
	Items    []BoardItem `json:"items"`
}

// BoardItem is an item as the board shows it: what atask ls shows, without
// the description and the report.
type BoardItem struct {
	ID        int64        `json:"id"`
	Status    string       `json:"status"`
	Priority  int          `json:"priority"`
	Title     string       `json:"title"`
	Assignee  string       `json:"assignee"`
	Labels    []string     `json:"labels"`
	Thread    string       `json:"thread"`
	Due       string       `json:"due"`
	Links     []store.Link `json:"links"`
	CreatedAt string       `json:"created_at"`
	UpdatedAt string       `json:"updated_at"`
	ClosedAt  *string      `json:"closed_at"`
}

func NewBoardItem(it store.Item) BoardItem {
	return BoardItem{ID: it.ID, Status: it.Status, Priority: it.Priority, Title: it.Title, Assignee: it.Assignee,
		Labels: it.Labels, Thread: it.Thread, Due: it.Due, Links: it.Links, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt, ClosedAt: it.ClosedAt}
}

// Item is the board item as a store.Item (without description and report).
func (b BoardItem) Item() store.Item {
	return store.Item{ID: b.ID, Status: b.Status, Priority: b.Priority, Title: b.Title, Assignee: b.Assignee,
		Labels: b.Labels, Thread: b.Thread, Due: b.Due, Links: b.Links, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt, ClosedAt: b.ClosedAt}
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

var boardSections = []BoardSection{
	{Key: SectionPeople, Title: "Waiting for people",
		Desc: "Items a person has to do (open) or to answer (waiting, review): assigned to a name of kind person in [assignees]."},
	{Key: SectionAnswers, Title: "Waiting for an answer or a check",
		Desc: "Questions, requests and finished work (waiting, review) that an agent, or nobody yet, has to answer or check."},
	{Key: SectionProgress, Title: "In progress",
		Desc: "Open items an agent has in hand."},
}

// SectionOf is the board section of an item, or "" when the item is not in
// one (finished, parked, or open with nobody assigned).
func SectionOf(cfg config.Config, it store.Item) string {
	switch it.Status {
	case config.StatusOpen, config.StatusWaiting, config.StatusReview:
	default:
		return ""
	}
	switch {
	case cfg.IsPerson(it.Assignee):
		return SectionPeople
	case it.Status != config.StatusOpen:
		return SectionAnswers
	case it.Assignee != "":
		return SectionProgress
	}
	return ""
}

// LoadBoard reads the unfinished and parked items (with every one of the
// labels) and sorts them onto the board.
func LoadBoard(ctx context.Context, st *store.Store, cfg config.Config, labels []string) (Board, error) {
	f := store.Filter{Labels: labels, Statuses: []string{config.StatusOpen, config.StatusWaiting, config.StatusReview}}
	for _, s := range cfg.Statuses {
		if s.Parked() {
			f.Statuses = append(f.Statuses, s.Name)
		}
	}
	list, err := st.List(ctx, f)
	if err != nil {
		return Board{}, err
	}
	return NewBoard(cfg, list), nil
}

// NewBoard sorts items (in the order atask ls lists them) onto the board.
// Finished items, and statuses config.toml does not list as parked, are left
// out.
func NewBoard(cfg config.Config, items []store.Item) Board {
	b := Board{People: cfg.People(), NotAssigned: []BoardItem{}, Parked: []StatusCount{}}
	groups := map[string]map[string]*BoardGroup{}
	parked := map[string]int{}
	for _, it := range items {
		sec := SectionOf(cfg, it)
		if sec == "" {
			if it.Status == config.StatusOpen {
				b.NotAssigned = append(b.NotAssigned, NewBoardItem(it))
			} else if s, ok := cfg.Status(it.Status); ok && s.Parked() {
				parked[it.Status]++
			}
			continue
		}
		if groups[sec] == nil {
			groups[sec] = map[string]*BoardGroup{}
		}
		g := groups[sec][it.Assignee]
		if g == nil {
			info := cfg.JudgeAssignee(it.Assignee)
			g = &BoardGroup{Assignee: it.Assignee, Person: info.Kind == config.KindPerson, Allowed: info.Allowed, Items: []BoardItem{}}
			groups[sec][it.Assignee] = g
		}
		g.Items = append(g.Items, NewBoardItem(it))
	}
	for _, s := range boardSections {
		s.Groups = []BoardGroup{}
		for _, g := range groups[s.Key] {
			s.Groups = append(s.Groups, *g)
			s.Count += len(g.Items)
		}
		sort.Slice(s.Groups, func(i, j int) bool { return groupBefore(cfg, s.Groups[i], s.Groups[j]) })
		b.Sections = append(b.Sections, s)
	}
	for _, s := range cfg.Statuses {
		if n := parked[s.Name]; n > 0 {
			b.Parked = append(b.Parked, StatusCount{Status: s.Name, Count: n})
		}
	}
	return b
}

// groupBefore orders the assignees: the people in the order [assignees] lists
// them, then the other names by name, then nobody.
func groupBefore(cfg config.Config, a, b BoardGroup) bool {
	if a.Person != b.Person {
		return a.Person
	}
	if a.Person {
		if ra, rb := cfg.PersonRank(a.Assignee), cfg.PersonRank(b.Assignee); ra != rb {
			return ra < rb
		}
		return a.Assignee < b.Assignee
	}
	if (a.Assignee == "") != (b.Assignee == "") {
		return b.Assignee == ""
	}
	return a.Assignee < b.Assignee
}
