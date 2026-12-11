package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/kmk2t/atask/internal/store"
)

// The test binary doubles as a child process: when this variable is set,
// TestMain runs the worker loop instead of the tests.
const childEnv = "ATASK_TEST_CONCURRENT_CHILD"

func TestMain(m *testing.M) {
	if spec := os.Getenv(childEnv); spec != "" {
		os.Exit(childMain(spec))
	}
	os.Exit(m.Run())
}

// childMain posts n requests and finishes every other one with a note, each
// through a full CLI run (open the database, write, close), like separate
// atask invocations. spec is "<db>|<worker>|<n>".
func childMain(spec string) int {
	parts := strings.Split(spec, "|")
	if len(parts) != 3 {
		fmt.Fprintln(os.Stderr, "bad spec", spec)
		return 99
	}
	db, worker := parts[0], parts[1]
	n, _ := strconv.Atoi(parts[2])
	env := map[string]string{"ATASK_ROLE": "w" + worker}
	w, _ := strconv.Atoi(worker)
	thread := fmt.Sprintf("t%d", w%2) // workers share threads
	for i := 0; i < n; i++ {
		var out, errb bytes.Buffer
		code := Run([]string{"--db", db, "post", "request", fmt.Sprintf("w%s-%d", worker, i), "--thread", thread},
			env, strings.NewReader(""), &out, &errb)
		if code != 0 || errb.Len() > 0 {
			fmt.Fprintf(os.Stderr, "post: exit %d: %s", code, errb.String())
			return 1
		}
		if i%2 == 1 {
			continue
		}
		id := strings.TrimSpace(out.String())
		if code := Run([]string{"--db", db, "done", id, "-m", "ok " + id}, env, strings.NewReader(""), &out, &errb); code != 0 || errb.Len() > 0 {
			fmt.Fprintf(os.Stderr, "done %s: exit %d: %s", id, code, errb.String())
			return 1
		}
	}
	return 0
}

// TestConcurrentWriters: several processes post and finish items at the same
// time; every write lands exactly once and only on its own item.
func TestConcurrentWriters(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns processes")
	}
	const workers, perWorker = 4, 200
	h := newHarness(t)
	h.mustRun("init")
	db := filepath.Join(h.workspace(), "atask.db")

	var wg sync.WaitGroup
	errs := make([]error, workers)
	outs := make([][]byte, workers)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%s|%d|%d", childEnv, db, w, perWorker))
			outs[w], errs[w] = cmd.CombinedOutput()
		}(w)
	}
	wg.Wait()
	for w := range errs {
		if errs[w] != nil || len(outs[w]) > 0 {
			t.Fatalf("worker %d: %v\n%s", w, errs[w], outs[w])
		}
	}

	ctx := context.Background()
	st, err := store.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	all, err := st.List(ctx, store.Filter{ByID: true})
	if err != nil {
		t.Fatal(err)
	}
	total := workers * perWorker
	if len(all) != total {
		t.Fatalf("items = %d, want %d", len(all), total)
	}
	done := 0
	seen := map[string]bool{}
	for i, it := range all {
		if it.ID != int64(i+1) {
			t.Fatalf("item %d has number %d", i+1, it.ID)
		}
		if seen[it.Title] {
			t.Fatalf("duplicate item %s", it.Title)
		}
		seen[it.Title] = true
		worker := it.Title[1:strings.Index(it.Title, "-")]
		n, _ := strconv.Atoi(it.Title[strings.Index(it.Title, "-")+1:])
		w, _ := strconv.Atoi(worker)
		if it.Thread != fmt.Sprintf("t%d", w%2) || len(it.Labels) != 1 || it.Labels[0] != "request" {
			t.Fatalf("%s: thread %s labels %v", it.Title, it.Thread, it.Labels)
		}
		comments, err := st.Comments(ctx, it.ID)
		if err != nil {
			t.Fatal(err)
		}
		if n%2 == 1 {
			if it.Status != "waiting" || it.ClosedAt != nil || len(comments) != 0 {
				t.Fatalf("%s is %s with %d comments, want waiting with none", it.Title, it.Status, len(comments))
			}
			continue
		}
		done++
		if it.Status != "done" || it.ClosedAt == nil {
			t.Fatalf("%s is %s, want done", it.Title, it.Status)
		}
		if len(comments) != 1 || comments[0].Author != "w"+worker || comments[0].Body != fmt.Sprintf("ok %d", it.ID) {
			t.Fatalf("%s: comments %+v", it.Title, comments)
		}
	}
	if want := workers * ((perWorker + 1) / 2); done != want {
		t.Fatalf("done = %d, want %d", done, want)
	}
	// The queries agree with what was written.
	if got, want := h.mustRun("counts"), fmt.Sprintf("t0\t%d\nt1\t%d\n", total/2, total/2); got != want {
		t.Errorf("counts = %q, want %q", got, want)
	}
	if got, want := h.mustRun("open-count", "t0"), fmt.Sprintf("%d\n", total/4); got != want {
		t.Errorf("open-count = %q, want %q", got, want)
	}
	// The first writes of the day raced for the daily copy: there is exactly one, and it opens.
	files, err := os.ReadDir(filepath.Join(h.workspace(), "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || !dailyName.MatchString(files[0].Name()) {
		t.Fatalf("backups = %v", files)
	}
	copied, err := store.Open(ctx, filepath.Join(h.workspace(), "backups", files[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	copied.Close()
}
