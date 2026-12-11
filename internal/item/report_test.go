package item

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/store"
)

// TestReportAppendsConcurrently: writers with their own connections add to
// the same report at once; every line lands exactly once.
func TestReportAppendsConcurrently(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "atask.db")
	cfg := config.Default()
	service := func(role string) *Service {
		st, err := store.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return &Service{Store: st, Config: cfg, Actor: role, Now: time.Now}
	}
	id, err := service("lead").Add(ctx, AddInput{Title: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	const writers, each = 4, 25
	var wg sync.WaitGroup
	errc := make(chan error, writers*each)
	for w := 0; w < writers; w++ {
		s := service(fmt.Sprintf("w%d", w))
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				if err := s.Report(ctx, id, fmt.Sprintf("w%d-%d", w, i), false); err != nil {
					errc <- err
				}
			}
		}(w)
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		t.Fatal(err)
	}
	it, err := service("lead").Store.Item(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(it.Report, "\n\n")
	seen := map[string]bool{}
	for _, l := range lines {
		if seen[l] {
			t.Fatalf("%q written twice", l)
		}
		seen[l] = true
	}
	if len(seen) != writers*each {
		t.Fatalf("%d entries, want %d", len(seen), writers*each)
	}
}
