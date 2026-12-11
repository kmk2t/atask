package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/store"
)

// TestGoldenQueries walks through the four queries with the default config.
func TestGoldenQueries(t *testing.T) {
	h := newHarness(t)
	tr := &transcript{h: h}
	in := func(thread string, args ...string) step {
		return step{args: args, env: map[string]string{"ATASK_THREAD": thread}}
	}
	tr.run([]step{
		a("init"),
		a("counts"),
		a("counts", "--format", "json"),
		in("a", "post", "start", "started"),
		a("awaiting", "a"),
		a("open-count", "a"),
		a("counts"),
		in("a", "post", "request", "PR 作成"),
		a("awaiting", "a"),
		a("awaiting", "a", "--format", "tsv"),
		a("awaiting", "a", "--format", "json"),
		a("open-count", "a"),
		a("counts"),
		// a report that needs no answer does not count, and the request is no longer the newest item
		in("a", "post", "decision", "going with x"),
		a("awaiting", "a"),
		a("open-count", "a"),
		in("a", "post", "done", "merged"),
		a("awaiting", "a"),
		a("awaiting", "a", "--format", "tsv"),
		// handing it to someone else does not end the wait
		a("edit", "4", "-a", "carol"),
		a("awaiting", "a"),
		a("done", "4"),
		a("awaiting", "a"),
		a("awaiting", "a", "--format", "json"),
		a("open-count", "a"),
		in("b", "post", "blocker", "stuck"),
		in("b", "keep-open", "dev server\trunning"),
		// the keep-open item is not what the thread waits on, and is not counted
		a("awaiting", "b", "--format", "tsv"),
		a("open-count", "b"),
		a("counts"),
		a("counts", "--format", "tsv"),
		a("counts", "--format", "json"),
		a("keep", "b"),
		a("keep", "b", "--format", "json"),
		a("keep", "a"),
		a("keep", "a", "--format", "json"),
		// items added by hand: the label decides for counts, the status for the rest
		a("add", "a todo of this work", "--thread", "c"),
		a("open-count", "c"),
		a("awaiting", "c"),
		a("add", "asked by hand", "--thread", "c", "-s", "waiting"),
		a("awaiting", "c", "--format", "tsv"),
		a("add", "labelled by hand", "--thread", "c", "-l", "question"),
		a("awaiting", "c"),
		a("counts"),
		a("add", "no thread", "-s", "waiting", "-l", "question"),
		a("counts"),
		// a thread without items is "nothing", not an error
		a("awaiting", "nope"),
		a("awaiting", "nope", "--format", "json"),
		a("open-count", "nope"),
		a("open-count", "nope", "--format", "json"),
		a("open-count", "b", "--format", "json"),
		a("keep", "nope"),
		a("open-count", ""),
		a("awaiting"),
		a("counts", "x"),
	})
	tr.check("queries")
}

// TestQueriesAcceptance is the ticket's criterion for the four queries.
func TestQueriesAcceptance(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.env["ATASK_THREAD"] = "web__login"
	check := func(when, counts, awaiting, openCount string) {
		t.Helper()
		if got := h.mustRun("counts"); got != counts {
			t.Errorf("%s: counts = %q, want %q", when, got, counts)
		}
		if got := h.mustRun("awaiting", "web__login", "--format", "tsv"); got != awaiting {
			t.Errorf("%s: awaiting = %q, want %q", when, got, awaiting)
		}
		if got := h.mustRun("open-count", "web__login"); got != openCount {
			t.Errorf("%s: open-count = %q, want %q", when, got, openCount)
		}
	}
	check("empty", "", "", "-\n")
	h.mustRun("post", "start", "Login form")
	h.mustRun("post", "decision", "no password reset")
	check("start and decision are not counted", "web__login\t0\n", "", "0\n")
	id := strings.TrimSpace(h.mustRun("post", "question", "Password reset?"))
	check("post question", "web__login\t1\n", "question\t"+id+"\n", "1\n")
	if got := h.mustRun("awaiting", "web__login"); got != "question\n" {
		t.Errorf("awaiting (text) = %q", got)
	}
	h.mustRun("done", id, "-m", "No.")
	check("done", "web__login\t1\n", "", "0\n")
	if got := h.mustRun("keep", "web__login"); got != "" {
		t.Errorf("keep = %q", got)
	}
	h.mustRun("keep-open", "dev server")
	if got := h.mustRun("keep", "web__login"); got != "dev server\n" {
		t.Errorf("keep = %q", got)
	}
	check("keep-open changes none of them", "web__login\t1\n", "", "0\n")
}

// TestQueriesUseConfiguredPresets: which names wait comes from [post].
func TestQueriesUseConfiguredPresets(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.writeConfig(`
[post]
note = { status = "done" }
ask  = { status = "waiting", assignee = "lead" }
`)
	h.mustRun("post", "note", "n", "--thread", "x")
	h.mustRun("post", "ask", "q", "--thread", "x")
	if got := h.mustRun("awaiting", "x"); got != "ask\n" {
		t.Errorf("awaiting = %q", got)
	}
	if got := h.mustRun("counts"); got != "x\t1\n" {
		t.Errorf("counts = %q", got)
	}
	if got := h.mustRun("ls", "-a", "lead"); got != "atask-2       [waiting] q +ask @lead (x)\n" {
		t.Errorf("ls -a lead = %q", got)
	}
}

// TestCountsSpeed: counts over 100 threads and 5,000 items, called the way a
// polling loop calls it (opening the workspace each time), takes less than 50ms.
func TestCountsSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip("speed check")
	}
	h := newHarness(t)
	h.mustRun("init")
	seed(t, filepath.Join(h.workspace(), "atask.db"), 100, 5000)
	out := h.mustRun("counts")
	if got := strings.Count(out, "\n"); got != 100 {
		t.Fatalf("counts printed %d lines", got)
	}
	// 1,250 requests over 100 threads
	if !strings.HasPrefix(out, "t000\t13\nt001\t13\n") || !strings.HasSuffix(out, "t099\t12\n") {
		t.Fatalf("counts starts with %q", out[:20])
	}
	best := time.Hour
	for i := 0; i < 5; i++ {
		start := time.Now()
		h.mustRun("counts")
		if d := time.Since(start); d < best {
			best = d
		}
	}
	t.Logf("counts, 100 threads / 5000 items: best of 5 = %s", best)
	if best >= 50*time.Millisecond {
		t.Errorf("counts took %s, want < 50ms", best)
	}
}

func BenchmarkQueries(b *testing.B) {
	dir := b.TempDir()
	db := filepath.Join(dir, "atask.db")
	seed(b, db, 100, 5000)
	app := &App{Now: time.Now, Getwd: func() (string, error) { return dir, nil }}
	for _, args := range [][]string{{"counts"}, {"awaiting", "t050"}, {"open-count", "t050"}, {"keep", "t050"}} {
		b.Run(args[0], func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				var out, errb strings.Builder
				if code := app.Run(append([]string{"--db", db}, args...), map[string]string{"HOME": dir}, strings.NewReader(""), &out, &errb); code != 0 {
					b.Fatal(errb.String())
				}
			}
		})
	}
}

// seed writes items spread over threads t000…: every fourth one is a
// request (half of them still waiting), the others are reports.
func seed(tb testing.TB, path string, threads, items int) {
	tb.Helper()
	st, err := store.Open(context.Background(), path)
	if err != nil {
		tb.Fatal(err)
	}
	defer st.Close()
	names := []string{"request", "start", "decision", "start"}
	at := "2026-01-01T00:00:00+09:00"
	err = st.Write(context.Background(), func(tx *store.Tx) error {
		for i := 0; i < items; i++ {
			it := store.Item{Thread: fmt.Sprintf("t%03d", i/4%threads), Title: "x", Status: "done",
				Labels: []string{names[i%4]}, CreatedAt: at, UpdatedAt: at, ClosedAt: &at}
			if names[i%4] == "request" && i/8%2 == 0 {
				it.Status, it.ClosedAt = "waiting", nil
			}
			if _, err := tx.InsertItem(it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
}
