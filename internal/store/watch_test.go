package store

import (
	"context"
	"testing"
)

// The version stays the same while nothing is written, and moves when this
// process or another connection to the same file commits.
func TestWatcherSeesCommits(t *testing.T) {
	s, path := openTemp(t)
	ctx := context.Background()
	w, err := s.Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	version := func() int64 {
		t.Helper()
		v, err := w.Version(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	add := func(st *Store, title string) {
		t.Helper()
		err := st.Write(ctx, func(tx *Tx) error {
			_, err := tx.InsertItem(Item{Title: title, Status: "open", CreatedAt: "2026-01-02T03:04:00+09:00", UpdatedAt: "2026-01-02T03:04:00+09:00"})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	v0 := version()
	if _, err := s.List(ctx, Filter{}); err != nil {
		t.Fatal(err)
	}
	if v := version(); v != v0 {
		t.Fatalf("version moved without a write: %d -> %d", v0, v)
	}
	add(s, "from this process")
	v1 := version()
	if v1 == v0 {
		t.Fatalf("version did not move after a write of this process (%d)", v0)
	}
	other, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	add(other, "from another connection")
	if v := version(); v == v1 {
		t.Fatalf("version did not move after a write of another connection (%d)", v1)
	}
}
