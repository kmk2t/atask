package item

import (
	"context"
	"sort"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

// Columns of the map. SectionPeople, SectionAnswers and SectionProgress are
// the board's sections; the map takes the items a coordinator holds out of
// "progress", and shows what the board only counts.
const (
	ColumnLater    = "later"    // parked, or open with nobody
	ColumnHeld     = "held"     // open with a coordinator: to hand out or to decide
	ColumnFinished = "finished" // done in the last MapDays days
)

// MapColumns are the columns in the order the page shows them.
var MapColumns = []string{ColumnLater, ColumnHeld, SectionProgress, SectionAnswers, SectionPeople, ColumnFinished}

// MapDays is how many days of finished items the map has, today included.
const MapDays = 7

// Kinds of holder.
const (
	HolderPerson      = "person"
	HolderCoordinator = "coordinator"
	HolderAgent       = "agent"
)

// WorkMap is every unfinished item (parked ones too) and the ones done in the
// last days, each in its column, with what the page needs to draw them.
type WorkMap struct {
	Now     string              `json:"now"`
	Columns []string            `json:"columns"`
	Items   []MapItem           `json:"items"`
	Days    []DayCount          `json:"days"`
	Holders []MapHolder         `json:"holders"`
	Groups  []config.LabelGroup `json:"groups"`
	Labels  []config.LabelInfo  `json:"labels"`
}

type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// MapHolder is who has items: a fixed name of [assignees], or every name of
// one shape ("worker:{repo}/{task}").
type MapHolder struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	Desc string `json:"desc"`
}

type MapItem struct {
	BoardItem
	Column    string      `json:"column"`
	Holder    string      `json:"holder"` // MapHolder.Key, "" for nobody
	Post      string      `json:"post"`   // the [post] name of a report
	Parent    int64       `json:"parent,omitempty"`
	Children  *ChildCount `json:"children,omitempty"`
	BlockedBy []MapRef    `json:"blocked_by,omitempty"` // only the unfinished ones
	Work      *MapWork    `json:"work,omitempty"`       // in progress only
}

type MapRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// MapWork is what the thread of an item in progress tells about it.
type MapWork struct {
	ActiveAt string      `json:"active_at"` // the last change in the thread
	LastPost *ThreadPost `json:"last_post"`
	WaitsFor *MapWait    `json:"waits_for"` // the report that holds the thread up
}

type MapWait struct {
	ID       int64  `json:"id"`
	Post     string `json:"post"`
	Assignee string `json:"assignee"`
	Person   bool   `json:"person"`
	Since    string `json:"since"`
}

// ColumnOf is the column of an item, or "" when the map leaves it out
// (cancelled, or a status config.toml does not list).
func ColumnOf(cfg config.Config, it store.Item) string {
	switch sec := SectionOf(cfg, it); {
	case sec == SectionProgress && cfg.IsCoordinator(it.Assignee):
		return ColumnHeld
	case sec != "":
		return sec
	}
	if it.Status == config.StatusDone {
		return ColumnFinished
	}
	if s, ok := cfg.Status(it.Status); it.Status == config.StatusOpen || ok && s.Parked() {
		return ColumnLater
	}
	return ""
}

// isReport tells a report from work: an item atask post filed as something
// other than open. (A preset filed as open, such as a problem found on the
// way, is work to do.)
func isReport(cfg config.Config, it store.Item) bool {
	p, ok := cfg.Preset(PostKind(cfg, it))
	return ok && p.Status != config.StatusOpen
}

func holderOf(cfg config.Config, assignee string) MapHolder {
	info := cfg.JudgeAssignee(assignee)
	h := MapHolder{Key: assignee, Kind: HolderAgent, Desc: info.Desc}
	if info.Shape != "" {
		h.Key = info.Shape
	}
	switch {
	case info.Kind == config.KindPerson:
		h.Kind = HolderPerson
	case cfg.IsCoordinator(assignee):
		h.Kind = HolderCoordinator
	}
	return h
}

// LoadMap reads the map as of now.
func LoadMap(ctx context.Context, st *store.Store, cfg config.Config, now time.Time) (WorkMap, error) {
	m := WorkMap{Now: now.Format(time.RFC3339), Columns: MapColumns, Items: []MapItem{}, Days: []DayCount{},
		Holders: []MapHolder{}, Groups: []config.LabelGroup{}, Labels: []config.LabelInfo{}}
	dayAt := map[string]int{}
	for i := 0; i < MapDays; i++ {
		day := now.AddDate(0, 0, i-MapDays+1).Format(time.DateOnly)
		dayAt[day] = i
		m.Days = append(m.Days, DayCount{Day: day})
	}

	f := store.Filter{Statuses: []string{config.StatusOpen, config.StatusWaiting, config.StatusReview}}
	for _, s := range cfg.Statuses {
		if s.Parked() {
			f.Statuses = append(f.Statuses, s.Name)
		}
	}
	unfinished, err := st.List(ctx, f)
	if err != nil {
		return WorkMap{}, err
	}
	finished, err := st.List(ctx, store.Filter{Statuses: []string{config.StatusDone}, ClosedSince: m.Days[0].Day})
	if err != nil {
		return WorkMap{}, err
	}
	sort.SliceStable(finished, func(i, j int) bool { return *finished[i].ClosedAt > *finished[j].ClosedAt })
	parts, err := st.List(ctx, store.Filter{Grep: partOfText, ByID: true})
	if err != nil {
		return WorkMap{}, err
	}
	threads, err := LoadThreads(ctx, st, cfg, "")
	if err != nil {
		return WorkMap{}, err
	}
	names, err := st.LabelNames(ctx)
	if err != nil {
		return WorkMap{}, err
	}

	rel := newRelations(parts)
	titles := map[int64]string{}
	for _, it := range unfinished {
		titles[it.ID] = it.Title
	}
	byThread := map[string]ThreadSummary{}
	for _, t := range threads {
		byThread[t.Thread] = t
	}
	holders, labels := map[string]MapHolder{}, map[string]bool{}
	add := func(it store.Item) {
		mi := MapItem{BoardItem: NewBoardItem(it), Column: ColumnOf(cfg, it), Post: PostKind(cfg, it),
			Parent: ParentOf(it.Body), Children: rel.children[it.ID]}
		if it.Assignee != "" {
			h := holderOf(cfg, it.Assignee)
			holders[h.Key], mi.Holder = h, h.Key
		}
		for _, l := range it.Labels {
			labels[l] = true
		}
		if mi.Column != ColumnFinished {
			for _, id := range rel.blockers(it) {
				if title, ok := titles[id]; ok {
					mi.BlockedBy = append(mi.BlockedBy, MapRef{ID: id, Title: title})
				}
			}
		}
		if mi.Column == SectionProgress {
			mi.Work = workOf(it, byThread[it.Thread])
		}
		m.Items = append(m.Items, mi)
	}
	for _, it := range unfinished {
		add(it)
	}
	for _, it := range finished {
		if isReport(cfg, it) {
			continue
		}
		add(it)
		if i, ok := dayAt[(*it.ClosedAt)[:min(len(*it.ClosedAt), len(time.DateOnly))]]; ok {
			m.Days[i].Count++
		}
	}

	for _, h := range holders {
		m.Holders = append(m.Holders, h)
	}
	rank := map[string]int{HolderPerson: 0, HolderCoordinator: 1, HolderAgent: 2}
	sort.Slice(m.Holders, func(i, j int) bool {
		a, b := m.Holders[i], m.Holders[j]
		if rank[a.Kind] != rank[b.Kind] {
			return rank[a.Kind] < rank[b.Kind]
		}
		return a.Key < b.Key
	})
	if cfg.Labels != nil {
		m.Groups = append(m.Groups, cfg.Labels.Groups...)
	}
	for _, l := range cfg.AllLabels(Registry(names), sortedKeys(labels)) {
		if labels[l.Name] {
			m.Labels = append(m.Labels, l)
		}
	}
	return m, nil
}

func workOf(it store.Item, t ThreadSummary) *MapWork {
	w := &MapWork{ActiveAt: max(it.UpdatedAt, t.UpdatedAt)}
	if n := len(t.Posts); n > 0 {
		w.LastPost = &t.Posts[n-1]
	}
	if a := t.Awaiting; a != nil {
		w.WaitsFor = &MapWait{ID: a.ID, Assignee: a.Assignee, Person: t.Person, Since: t.Since}
		for _, p := range t.Posts {
			if p.ID == a.ID {
				w.WaitsFor.Post = p.Kind
			}
		}
	}
	return w
}
