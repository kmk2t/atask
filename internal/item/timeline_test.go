package item

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kmk2t/atask/internal/store"
)

func at(hhmm string) string { return "2026-12-21T" + hhmm + ":00+09:00" }

func tlItem(id int64, created, status, assignee string, closed string, labels ...string) store.Item {
	it := threadItem(id, status, assignee, labels...)
	it.CreatedAt, it.UpdatedAt = at(created), at(created)
	if closed != "" {
		c := at(closed)
		it.ClosedAt, it.UpdatedAt = &c, c
	}
	return it
}

func tlComment(id, itemID int64, created, author string) store.Comment {
	return store.Comment{ID: id, ItemID: itemID, Author: author, Body: fmt.Sprintf("comment %d", id), CreatedAt: at(created)}
}

func noon(t *testing.T) time.Time {
	t.Helper()
	now, err := time.Parse(TimeLayout, at("12:00"))
	if err != nil {
		t.Fatal(err)
	}
	return now
}

// describe writes a row as one short line, for comparing whole timelines.
func describe(r TimelineRow) string {
	clock := func(s string) string { return s[11:16] }
	switch r.Type {
	case RowItem:
		return fmt.Sprintf("%s item %d %s", clock(r.At), r.ItemID, r.Kind)
	case RowComment:
		return fmt.Sprintf("%s comment %d by %s closes=%v", clock(r.At), r.ItemID, r.Author, r.Closes)
	case RowClosed:
		return fmt.Sprintf("%s closed %d", clock(r.At), r.ItemID)
	case RowGap:
		return fmt.Sprintf("gap %s-%s %dm wait=%v turn=%s person=%v", clock(r.At), clock(r.To), r.Minutes, r.Wait, r.Turn, r.Person)
	}
	return "?" + r.Type
}

func wantRows(t *testing.T, tl Timeline, want []string) {
	t.Helper()
	var got []string
	for _, r := range tl.Rows {
		got = append(got, describe(r))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestBuildTimeline(t *testing.T) {
	cfg := parse(t, threadsConfig)
	items := []store.Item{
		tlItem(1, "10:00", "open", "lead", ""),
		tlItem(2, "10:00", "done", "", "10:00", "start"),        // closed when it was made: no closed row
		tlItem(3, "10:05", "done", "user", "10:40", "question"), // answered with done -m
		tlItem(4, "10:50", "done", "lead", "11:10"),             // closed without a note
		tlItem(5, "11:30", "done", "", "11:30", "decision"),     // a post made closed, later than item 4 closed
	}
	comments := []store.Comment{
		tlComment(1, 3, "10:40", "user"), // the note item 3 was closed with
		tlComment(2, 1, "10:49", "lead"), // 9 minutes later: no gap
		tlComment(3, 4, "10:50", "lead"), // same time as item 4: after it
		tlComment(4, 1, "10:50", "lead"), // same time, lower item number: before item 4
	}
	tl := BuildTimeline(cfg, "web__login", items, comments, noon(t))
	if tl.Summary.State != ThreadWorking || tl.Summary.Turn != "lead" {
		t.Fatalf("summary = %+v", tl.Summary)
	}
	wantRows(t, tl, []string{
		"10:00 item 1 ",
		"10:00 item 2 start",
		"10:05 item 3 question",
		"gap 10:05-10:40 35m wait=true turn=user person=true",
		"10:40 comment 3 by user closes=true",
		"10:49 comment 1 by lead closes=false",
		"10:50 comment 1 by lead closes=false",
		"10:50 item 4 ",
		"10:50 comment 4 by lead closes=false",
		"gap 10:50-11:10 20m wait=false turn=lead person=false",
		"11:10 closed 4",
		"gap 11:10-11:30 20m wait=false turn=lead person=false",
		"11:30 item 5 decision",
		"gap 11:30-12:00 30m wait=false turn=lead person=false",
	})
	if r := tl.Rows[0]; r.Item == nil || r.Item.Title != "item 1" {
		t.Errorf("item row = %+v", r)
	}
}

func TestBuildTimelineEnds(t *testing.T) {
	cfg := parse(t, threadsConfig)
	t.Run("a closed thread has no gap until now", func(t *testing.T) {
		tl := BuildTimeline(cfg, "x", []store.Item{tlItem(1, "10:00", "done", "lead", "10:30")}, nil, noon(t))
		wantRows(t, tl, []string{
			"10:00 item 1 ",
			"gap 10:00-10:30 30m wait=false turn=lead person=false",
			"10:30 closed 1",
		})
	})
	t.Run("an item waiting now waits until now", func(t *testing.T) {
		tl := BuildTimeline(cfg, "x", []store.Item{tlItem(1, "11:00", "open", "lead", ""), tlItem(2, "11:20", "waiting", "user", "", "question")},
			nil, noon(t))
		wantRows(t, tl, []string{
			"11:00 item 1 ",
			"gap 11:00-11:20 20m wait=false turn=lead person=false",
			"11:20 item 2 question",
			"gap 11:20-12:00 40m wait=true turn=user person=true",
		})
	})
	t.Run("the newest of two waits", func(t *testing.T) {
		tl := BuildTimeline(cfg, "x", []store.Item{
			tlItem(1, "10:00", "waiting", "user", "", "question"),
			tlItem(2, "11:00", "review", "lead", "", "done"),
		}, nil, noon(t))
		wantRows(t, tl, []string{
			"10:00 item 1 question",
			"gap 10:00-11:00 60m wait=true turn=user person=true",
			"11:00 item 2 done",
			"gap 11:00-12:00 60m wait=true turn=lead person=false",
		})
	})
}

func TestBuildTimelineCutsBodies(t *testing.T) {
	cfg := parse(t, threadsConfig)
	it := tlItem(1, "10:00", "open", "lead", "")
	it.Body = strings.Repeat("あ", MaxItemBody+50)
	short := tlItem(2, "10:00", "open", "lead", "")
	short.Body = "short"
	c := tlComment(1, 1, "10:01", "lead")
	c.Body = "a" + strings.Repeat("い", MaxCommentBody+50)
	tl := BuildTimeline(cfg, "x", []store.Item{it, short}, []store.Comment{c}, noon(t))
	body := map[string]string{}
	for _, r := range tl.Rows {
		body[describe(r)] = r.Body
	}
	for row, want := range map[string]int{"10:00 item 1 ": MaxItemBody, "10:00 item 2 ": 5,
		"10:01 comment 1 by lead closes=false": MaxCommentBody} {
		b := body[row]
		if !utf8.ValidString(b) || utf8.RuneCountInString(b) != want {
			t.Errorf("%s: %d characters (valid %v), want %d", row, utf8.RuneCountInString(b), utf8.ValidString(b), want)
		}
	}
	if !strings.HasPrefix(body["10:01 comment 1 by lead closes=false"], "aい") {
		t.Errorf("comment body = %.20q", body["10:01 comment 1 by lead closes=false"])
	}
}
