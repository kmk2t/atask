package item

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/store"
)

// Relations between items are written in the description, one line each:
//
//   - part of: atask-<n>
//   - blocked by: atask-<n>, T2
//
// (ブロック: is read like blocked by:.) The list mark is optional, the case
// does not matter and the colon may be full width. "part of" takes the number
// right after the colon. "blocked by" takes every atask-N on the line, and the
// ticket names (T2, API-3) outside parentheses; a name is looked up among the
// items with the same parent, by the first word of the title.
var (
	partOfLine    = regexp.MustCompile(`(?im)^[ \t]*(?:[-*+][ \t]+)?part of[ \t]*[:：][ \t]*atask-([0-9]+)`)
	blockedByLine = regexp.MustCompile(`(?im)^[ \t]*(?:[-*+][ \t]+)?(?:blocked by|ブロック)[ \t]*[:：][ \t]*(.*)$`)
	noBlocker     = regexp.MustCompile(`(?i)^(?:none\b|なし|無し)`)
	refInText     = regexp.MustCompile(`(?i)\batask-([0-9]+)`)
	inParens      = regexp.MustCompile(`\([^()]*\)|（[^（）]*）`)
	ticketName    = regexp.MustCompile(`\b[A-Za-z]+-?[0-9]+[a-z]?\b`)
	titleName     = regexp.MustCompile(`^[A-Za-z]+-?[0-9]+[a-z]?\b`)
)

const partOfText = "part of"

// ParentOf is the item the description says this one is part of, or 0.
func ParentOf(body string) int64 {
	m := partOfLine.FindStringSubmatch(body)
	if m == nil {
		return 0
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	return id
}

// blockersIn lists the item numbers and the ticket names on the "blocked by"
// lines of a description.
func blockersIn(body string) (ids []int64, names []string) {
	for _, m := range blockedByLine.FindAllStringSubmatch(body, -1) {
		if noBlocker.MatchString(m[1]) {
			continue
		}
		for _, r := range refInText.FindAllStringSubmatch(m[1], -1) {
			if id, err := strconv.ParseInt(r[1], 10, 64); err == nil {
				ids = append(ids, id)
			}
		}
		rest := refInText.ReplaceAllString(inParens.ReplaceAllString(m[1], " "), " ")
		names = append(names, ticketName.FindAllString(rest, -1)...)
	}
	return ids, names
}

// ChildCount is how far the items that are part of one item have come.
// Cancelled ones are not counted.
type ChildCount struct {
	Total int `json:"total"`
	Done  int `json:"done"`
}

type relations struct {
	children map[int64]*ChildCount
	tickets  map[int64]map[string][]int64 // parent, ticket name, items
}

// newRelations reads the relations from every item that may have a parent,
// finished ones too.
func newRelations(items []store.Item) relations {
	r := relations{children: map[int64]*ChildCount{}, tickets: map[int64]map[string][]int64{}}
	for _, it := range items {
		parent := ParentOf(it.Body)
		if parent == 0 || parent == it.ID {
			continue
		}
		if it.Status != "cancelled" {
			c := r.children[parent]
			if c == nil {
				c = &ChildCount{}
				r.children[parent] = c
			}
			c.Total++
			if Closed(it.Status) {
				c.Done++
			}
		}
		if name := titleName.FindString(it.Title); name != "" {
			if r.tickets[parent] == nil {
				r.tickets[parent] = map[string][]int64{}
			}
			key := strings.ToLower(name)
			r.tickets[parent][key] = append(r.tickets[parent][key], it.ID)
		}
	}
	return r
}

// blockers lists the items the description waits for, in the order written,
// each once. Names that no item with the same parent has are left out.
func (r relations) blockers(it store.Item) []int64 {
	ids, names := blockersIn(it.Body)
	if parent := ParentOf(it.Body); parent != 0 {
		for _, n := range names {
			ids = append(ids, r.tickets[parent][strings.ToLower(n)]...)
		}
	}
	seen := map[int64]bool{it.ID: true}
	out := []int64{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
