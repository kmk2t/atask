// Package migrate decides what the rows of a 0.x database (todos, inbox
// entries, keep-open marks and tickets) become in the current format (items
// and comments). It reads and writes nothing: store.ReadOld supplies the
// rows and store.MigrateV5 writes the result.
package migrate

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

// Options is what the mapping depends on besides the rows.
type Options struct {
	Config config.Config  // [post] presets decide the status and assignee of open entries
	Author string         // author of the comments made from closing notes
	Loc    *time.Location // zone of the dates (yyyy-MM-dd) of todos
}

// Plan is the result: the rows to write and the numbers to show.
type Plan struct {
	Items    []store.Item
	Comments []store.Comment

	Version  int   // schema version of the 0.x database
	Offset   int64 // added to the number of every entry
	Todos    int
	Entries  int
	Tickets  int
	Keeps    int
	Notes    int      // comments made from closing notes (all of Comments)
	NoOwner  int      // open entries that get no assignee ([post] names nobody for their kind)
	Changed  []string // threads for which awaiting / counts / open-count / keep answer differently afterwards
	Emptied  []string // threads without any item afterwards (they had no entries, todos, tickets or keep-open)
	firstNew int64    // first number after the entries
}

// TicketRange returns the first and last number of the items made from tickets.
func (p Plan) TicketRange() (first, last int64) {
	return p.firstNew, p.firstNew + int64(p.Tickets) - 1
}

// KeepRange returns the first and last number of the items made from keep-open marks.
func (p Plan) KeepRange() (first, last int64) {
	first = p.firstNew + int64(p.Tickets)
	return first, first + int64(p.Keeps) - 1
}

// StatusCounts returns the number of items per status.
func (p Plan) StatusCounts() map[string]int {
	m := map[string]int{}
	for _, it := range p.Items {
		m[it.Status]++
	}
	return m
}

// Build maps the rows of a 0.x database.
func Build(old store.OldData, opt Options) (Plan, error) {
	if opt.Loc == nil {
		opt.Loc = time.Local
	}
	p := Plan{Version: old.Version, Todos: len(old.Todos), Entries: len(old.Entries), Tickets: len(old.Tickets)}

	// Todos keep their numbers.
	var maxID int64
	for _, t := range old.Todos {
		if t.ID > maxID {
			maxID = t.ID
		}
		p.addTodo(t, opt)
	}

	// Entries move behind the todos: the smallest multiple of 1000 above the
	// highest todo number is added (nothing when there are no todos).
	if len(old.Todos) > 0 {
		p.Offset = (maxID/1000 + 1) * 1000
	}
	for _, e := range old.Entries {
		if id := e.ID + p.Offset; id > maxID {
			maxID = id
		}
		p.addEntry(e, opt)
	}

	// Tickets, then keep-open marks, get new numbers after the entries.
	p.firstNew = maxID + 1
	next := p.firstNew
	for _, t := range old.Tickets {
		p.addTicket(next, t)
		next++
	}
	for _, t := range old.Threads {
		if t.KeepOpen == "" {
			continue
		}
		p.Items = append(p.Items, store.Item{ID: next, Title: t.KeepOpen, Status: config.StatusOpen,
			Labels: []string{config.KeepLabel}, Thread: t.Name, CreatedAt: t.CreatedAt, UpdatedAt: t.CreatedAt})
		p.Keeps++
		next++
	}

	seen := map[int64]bool{}
	for _, it := range p.Items {
		if seen[it.ID] {
			return p, fmt.Errorf("two rows would become item %d", it.ID)
		}
		seen[it.ID] = true
	}
	p.Notes = len(p.Comments)
	p.compareQueries(old, opt.Config)
	return p, nil
}

func (p *Plan) comment(itemID int64, author, body, at string) {
	p.Comments = append(p.Comments, store.Comment{ItemID: itemID, Author: author, Body: body, CreatedAt: at})
}

func (p *Plan) addTodo(t store.OldTodo, opt Options) {
	it := store.Item{ID: t.ID, Title: t.Title, Assignee: t.Owner, Thread: t.Thread, UpdatedAt: t.UpdatedAt,
		Labels: cleanLabels(strings.Split(t.Labels, "\n"))}
	it.CreatedAt = dayStart(t.AddedOn, opt.Loc)
	if it.CreatedAt == "" {
		it.CreatedAt = t.UpdatedAt
	}

	var tail []string
	line := func(name, value string) {
		if value != "" {
			tail = append(tail, "- "+name+": "+value)
		}
	}
	line("待ち", t.Waiting)
	line("次", t.Next)
	line("場所", t.Place)
	for _, ref := range strings.Split(t.Refs, "\n") {
		line("参照", strings.TrimSpace(ref))
	}
	it.Body = withTail(t.Body, tail)

	switch t.Status {
	case "done":
		it.Status = config.StatusDone
	case "cancelled", "merged":
		it.Status = config.StatusCancelled
	default:
		it.Status = config.StatusOpen
		if t.Waiting != "" {
			it.Status = config.StatusWaiting
		}
	}
	if it.Status == config.StatusDone || it.Status == config.StatusCancelled {
		closed := dayStart(t.ClosedOn, opt.Loc)
		if closed == "" {
			closed = t.UpdatedAt
		}
		it.ClosedAt = &closed
		var note []string
		if t.Status == "merged" && t.MergedInto != 0 {
			note = append(note, item.Ref(t.MergedInto)+" にまとめた")
		}
		if t.CloseNote != "" {
			note = append(note, t.CloseNote)
		}
		if len(note) > 0 {
			p.comment(t.ID, opt.Author, strings.Join(note, "\n"), closed)
		}
	}
	p.Items = append(p.Items, it)
}

func (p *Plan) addEntry(e store.OldEntry, opt Options) {
	id := e.ID + p.Offset
	it := store.Item{ID: id, Title: e.Title, Thread: e.Thread, CreatedAt: e.CreatedAt, UpdatedAt: e.CreatedAt,
		Labels: cleanLabels([]string{e.Kind})}
	var tail []string
	if e.ReplyTo != 0 {
		tail = append(tail, "→ "+item.Ref(e.ReplyTo+p.Offset))
	}
	it.Body = withTail(e.Body, tail)
	if e.ResolvedAt != "" {
		it.UpdatedAt = e.ResolvedAt
	}
	if e.Status == "open" {
		// An open entry was waiting for someone: it stays so, whatever the preset says.
		it.Status = config.StatusWaiting
		if preset, ok := opt.Config.Preset(e.Kind); ok {
			it.Assignee = preset.Assignee
			if preset.Awaits() {
				it.Status = preset.Status
			}
		}
		if it.Assignee == "" {
			p.NoOwner++
		}
	} else {
		it.Status = config.StatusDone
		closed := it.UpdatedAt
		it.ClosedAt = &closed
	}
	if e.ResolveNote != "" {
		p.comment(id, opt.Author, e.ResolveNote, it.UpdatedAt)
	}
	p.Items = append(p.Items, it)
}

func (p *Plan) addTicket(id int64, t store.OldTicket) {
	it := store.Item{ID: id, Title: t.Title, Thread: t.Thread, CreatedAt: t.UpdatedAt, UpdatedAt: t.UpdatedAt}
	labels := []string{t.Series}
	switch t.Status {
	case "done":
		it.Status = config.StatusDone
	case "cancelled":
		it.Status = config.StatusCancelled
	case "review":
		it.Status = config.StatusReview
	default: // draft, ready, doing
		it.Status = config.StatusOpen
		labels = append(labels, t.Status)
	}
	it.Labels = cleanLabels(labels)
	if it.Status == config.StatusDone || it.Status == config.StatusCancelled {
		closed := t.UpdatedAt
		it.ClosedAt = &closed
	}

	lines := []string{"- チケット: " + t.Series + "/" + t.Key}
	lines = append(lines, "- ファイル: "+strings.TrimRight(t.Dir, "/")+"/"+t.Path)
	if len(t.Blockers) > 0 {
		keys := make([]string, len(t.Blockers))
		for i, b := range t.Blockers {
			keys[i] = b.Key
			if b.Series != t.Series {
				keys[i] = b.Series + "/" + b.Key
			}
		}
		lines = append(lines, "- ブロック: "+strings.Join(keys, ", "))
	}
	for _, g := range t.Gates {
		if g.MetAt != "" {
			continue
		}
		gate := "- gate: [" + g.Kind + "] " + g.Text
		if g.Ref != "" {
			gate += " (" + g.Ref + ")"
		}
		lines = append(lines, gate)
	}
	if t.Issue != "" {
		lines = append(lines, "- issue: "+t.Issue)
	}
	for _, ref := range strings.Split(t.Refs, "\n") {
		if ref = strings.TrimSpace(ref); ref != "" {
			lines = append(lines, "- 参照: "+ref)
		}
	}
	if t.SeriesTodo != 0 {
		lines = append(lines, "- todo: "+item.Ref(t.SeriesTodo))
	}
	if t.Repo != "" {
		lines = append(lines, "- repo: "+t.Repo)
	}
	it.Body = strings.Join(lines, "\n")
	p.Items = append(p.Items, it)
}

// withTail appends lines to a description, after an empty line.
func withTail(body string, tail []string) string {
	if len(tail) == 0 {
		return body
	}
	if body = strings.TrimRight(body, "\n"); body != "" {
		body += "\n\n"
	}
	return body + strings.Join(tail, "\n")
}

// dayStart turns yyyy-MM-dd into 00:00 of that day in loc, or "" when day
// is not a date.
func dayStart(day string, loc *time.Location) string {
	t, err := time.ParseInLocation("2006-01-02", day, loc)
	if err != nil {
		return ""
	}
	return t.Format(item.TimeLayout)
}

// cleanLabels makes labels of names: characters a label cannot hold become
// "-", and the result is sorted and unique.
func cleanLabels(names []string) []string {
	var out []string
	for _, n := range names {
		l := strings.Map(func(r rune) rune {
			if r == ',' || unicode.IsSpace(r) {
				return '-'
			}
			return r
		}, strings.TrimSpace(n))
		l = strings.TrimLeft(l, "-+@")
		if r := []rune(l); len(r) > config.MaxLabelLen {
			l = string(r[:config.MaxLabelLen])
		}
		if l != "" {
			out = append(out, l)
		}
	}
	return item.AddLabels(nil, out)
}

// answers is what the four queries for session managers say about one thread.
type answers struct {
	exists    bool   // open-count prints "-" when false
	count     int    // counts
	open      int    // open-count
	awaitName string // awaiting ("" when the thread waits on nothing)
	awaitID   int64
	keep      string // keep
}

// compareQueries works out what awaiting, counts, open-count and keep said
// for every thread in 0.x and what they say for the items of the plan, and
// records the threads where the two differ.
func (p *Plan) compareQueries(old store.OldData, cfg config.Config) {
	awaits := map[string]bool{}
	for _, name := range cfg.AwaitingNames() {
		awaits[name] = true
	}

	// 0.x: only entries counted; a thread existed once it had a row.
	before := map[string]*answers{}
	for _, t := range old.Threads {
		before[t.Name] = &answers{exists: true, keep: t.KeepOpen}
	}
	for _, e := range old.Entries { // ordered by number: the last one wins
		a := before[e.Thread]
		if a == nil {
			a = &answers{exists: true}
			before[e.Thread] = a
		}
		if awaits[e.Kind] {
			a.count++
		}
		a.awaitName, a.awaitID = "", 0
		if e.Status == "open" {
			a.open++
			if awaits[e.Kind] {
				a.awaitName, a.awaitID = e.Kind, e.ID+p.Offset
			}
		}
	}

	after := map[string]*answers{}
	items := append([]store.Item(nil), p.Items...)
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	for _, it := range items {
		if it.Thread == "" {
			continue
		}
		a := after[it.Thread]
		if a == nil {
			a = &answers{exists: true}
			after[it.Thread] = a
		}
		for _, l := range it.Labels {
			if awaits[l] {
				a.count++
				break
			}
		}
		waiting := it.Status == config.StatusWaiting || it.Status == config.StatusReview
		if waiting {
			a.open++
		}
		if it.HasLabel(config.KeepLabel) {
			if it.Status == config.StatusOpen {
				a.keep = it.Title
			}
			continue
		}
		a.awaitName, a.awaitID = "", 0
		if waiting {
			a.awaitName, a.awaitID = it.Status, it.ID
			for _, preset := range cfg.Post {
				if it.HasLabel(preset.Name) {
					a.awaitName = preset.Name
					break
				}
			}
		}
	}

	for name, b := range before {
		a, ok := after[name]
		switch {
		case !ok && *b == (answers{exists: true}):
			p.Emptied = append(p.Emptied, name)
		case !ok || *a != *b:
			p.Changed = append(p.Changed, name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			p.Changed = append(p.Changed, name)
		}
	}
	sort.Strings(p.Changed)
	sort.Strings(p.Emptied)
}
