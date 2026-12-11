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
	SectionAnswers  = "answers"  // waiting or review with an agent: an answer or a check
	SectionProgress = "progress" // open with an agent: in hand
)

// Board is the unfinished items by whose turn they are: the items people have
// to do or answer, the answers and checks agents owe, and the work agents have
// in hand. Open items without an assignee are nobody's turn yet; parked ones
// are put aside. Both are kept apart from the sections.
type Board struct {
	Sections   []BoardSection `json:"sections"`
	Unassigned []store.Item   `json:"unassigned"`
	Parked     []StatusCount  `json:"parked"`
	// People are the names in [assignees] people (empty: every assignee is an agent).
	People []string `json:"people"`
}

type BoardSection struct {
	Key    string       `json:"key"`
	Title  string       `json:"title"`
	Desc   string       `json:"desc"`
	Count  int          `json:"count"`
	Groups []BoardGroup `json:"groups"`
}

// BoardGroup is one assignee's items in a section ("" is no assignee).
type BoardGroup struct {
	Assignee string       `json:"assignee"`
	Person   bool         `json:"person"`
	Items    []store.Item `json:"items"`
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

var boardSections = []BoardSection{
	{Key: SectionPeople, Title: "Waiting for people",
		Desc: "Items a person has to do or to answer (open, waiting or review, assigned to one of [assignees] people)."},
	{Key: SectionAnswers, Title: "Waiting for an answer or a check",
		Desc: "Questions, requests and finished work that an agent has to answer or check (waiting or review)."},
	{Key: SectionProgress, Title: "In progress",
		Desc: "Open items an agent has in hand."},
}

// SectionOf is the board section of an item, or "" when the item is not on
// the board (finished, parked, or open without an assignee).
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

// LoadBoard reads the unfinished and parked items (with every one of labels)
// and sorts them onto the board.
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

// NewBoard sorts items (in the order they should be listed within an
// assignee) onto the board. Finished items and statuses config.toml does not
// list as parked are left out.
func NewBoard(cfg config.Config, items []store.Item) Board {
	b := Board{Unassigned: []store.Item{}, Parked: []StatusCount{}, People: append([]string{}, cfg.Assignees.People...)}
	groups := map[string]map[string]*BoardGroup{}
	parked := map[string]int{}
	for _, it := range items {
		sec := SectionOf(cfg, it)
		if sec == "" {
			if it.Status == config.StatusOpen {
				b.Unassigned = append(b.Unassigned, it)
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
			g = &BoardGroup{Assignee: it.Assignee, Person: cfg.IsPerson(it.Assignee), Items: []store.Item{}}
			groups[sec][it.Assignee] = g
		}
		g.Items = append(g.Items, it)
	}
	for _, s := range boardSections {
		s.Groups = []BoardGroup{}
		for _, g := range groups[s.Key] {
			s.Groups = append(s.Groups, *g)
			s.Count += len(g.Items)
		}
		sort.SliceStable(s.Groups, func(i, j int) bool { return groupBefore(cfg, s.Groups[i], s.Groups[j]) })
		b.Sections = append(b.Sections, s)
	}
	for _, s := range cfg.Statuses {
		if n := parked[s.Name]; n > 0 {
			b.Parked = append(b.Parked, StatusCount{Status: s.Name, Count: n})
		}
	}
	return b
}

func groupBefore(cfg config.Config, a, b BoardGroup) bool {
	if a.Person != b.Person {
		return a.Person
	}
	if a.Person {
		return indexOf(cfg.Assignees.People, a.Assignee) < indexOf(cfg.Assignees.People, b.Assignee)
	}
	if (a.Assignee == "") != (b.Assignee == "") {
		return b.Assignee == ""
	}
	return a.Assignee < b.Assignee
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return len(list)
}
