package migrate

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

func opts() Options {
	return Options{Config: config.Default(), Author: "human", Loc: time.FixedZone("", 9*3600)}
}

const at = "2026-01-01T10:00:00+09:00"

func todo(id int64) store.OldTodo {
	return store.OldTodo{ID: id, Title: "t", Status: "open", AddedOn: "2026-01-01", UpdatedAt: at}
}

func entry(id int64, thread, kind, status string) store.OldEntry {
	return store.OldEntry{ID: id, Thread: thread, Kind: kind, Title: "e", Status: status, CreatedAt: at}
}

// TestOffset: entries move behind the todos by the smallest multiple of
// 1000 above the highest todo number.
func TestOffset(t *testing.T) {
	cases := []struct {
		todos []int64
		want  int64
	}{
		{nil, 0}, {[]int64{1}, 1000}, {[]int64{310}, 1000}, {[]int64{3, 999}, 1000}, {[]int64{1000}, 2000}, {[]int64{2500, 7}, 3000},
	}
	for _, tc := range cases {
		old := store.OldData{Version: 4, Entries: []store.OldEntry{entry(1, "a", "start", "none"), entry(5, "a", "start", "none")}}
		for _, id := range tc.todos {
			old.Todos = append(old.Todos, todo(id))
		}
		old.Tickets = []store.OldTicket{{ID: 9, Series: "s", Key: "T1", Title: "x", Status: "draft", UpdatedAt: at}}
		p, err := Build(old, opts())
		if err != nil {
			t.Fatal(err)
		}
		if p.Offset != tc.want {
			t.Errorf("todos %v: offset %d, want %d", tc.todos, p.Offset, tc.want)
		}
		// the ticket follows the last entry
		if first, last := p.TicketRange(); first != tc.want+6 || last != first {
			t.Errorf("todos %v: ticket numbers %d–%d", tc.todos, first, last)
		}
	}
}

// TestQueriesThatChange: the plan names the threads for which the queries
// for session managers answer differently afterwards.
func TestQueriesThatChange(t *testing.T) {
	waitingTodo := todo(1)
	waitingTodo.Waiting, waitingTodo.Thread = "an answer", "a"
	labelled := todo(2)
	labelled.Labels, labelled.Thread = "question", "b"
	old := store.OldData{
		Version: 4,
		Threads: []store.OldThread{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}, {Name: "same"}, {Name: "empty"}},
		Todos:   []store.OldTodo{waitingTodo, labelled},
		Entries: []store.OldEntry{
			entry(1, "a", "start", "none"),
			entry(2, "b", "start", "none"),
			entry(3, "c", "start", "none"),
			entry(4, "d", "note", "open"),  // open, of a kind without a preset: now what the thread waits on
			entry(5, "e", "start", "open"), // open, of a kind that awaits nothing
			entry(6, "same", "question", "open"),
			entry(7, "same", "decision", "none"),
		},
		// a ticket in review is the newest item of its thread
		Tickets: []store.OldTicket{{ID: 1, Series: "s", Key: "T1", Title: "x", Status: "review", Thread: "c", UpdatedAt: at}},
	}
	p, err := Build(old, opts())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "c", "d", "e"}; !reflect.DeepEqual(p.Changed, want) {
		t.Errorf("changed = %v, want %v", p.Changed, want)
	}
	if want := []string{"empty"}; !reflect.DeepEqual(p.Emptied, want) {
		t.Errorf("emptied = %v, want %v", p.Emptied, want)
	}
}

func TestLabelsAndTimes(t *testing.T) {
	td := todo(1)
	td.Labels = "ok\nwith space\n-dash\na,b\n" + strings.Repeat("あ", 50)
	td.AddedOn = "not a date"
	closed := todo(2)
	closed.Status, closed.ClosedOn = "done", ""
	merged := todo(3)
	merged.Status, merged.ClosedOn, merged.MergedInto, merged.CloseNote = "merged", "2026-01-03", 2, "same thing"
	old := store.OldData{Version: 4, Todos: []store.OldTodo{td, closed, merged},
		Entries: []store.OldEntry{entry(1, "a", "two words", "none")}}
	p, err := Build(old, opts())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a-b", "dash", "ok", "with-space", strings.Repeat("あ", 40)}
	if got := p.Items[0].Labels; !reflect.DeepEqual(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
	for _, l := range append(p.Items[0].Labels, p.Items[3].Labels...) {
		if err := config.CheckLabel(l); err != nil {
			t.Errorf("label %q: %v", l, err)
		}
	}
	if got := p.Items[3].Labels; !reflect.DeepEqual(got, []string{"two-words"}) {
		t.Errorf("labels of the entry = %q", got)
	}
	// a date that cannot be read falls back to updated_at
	if p.Items[0].CreatedAt != at {
		t.Errorf("created_at = %q", p.Items[0].CreatedAt)
	}
	if got := p.Items[1].ClosedAt; got == nil || *got != at {
		t.Errorf("closed_at without closed_on = %v", got)
	}
	if got := p.Items[2]; got.Status != config.StatusCancelled || *got.ClosedAt != "2026-01-03T00:00:00+09:00" {
		t.Errorf("merged todo = %+v", got)
	}
	wantComment := store.Comment{ItemID: 3, Author: "human", Body: "atask-2 にまとめた\nsame thing", CreatedAt: "2026-01-03T00:00:00+09:00"}
	if len(p.Comments) != 1 || p.Comments[0] != wantComment {
		t.Errorf("comments = %+v", p.Comments)
	}
}
