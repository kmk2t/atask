package item

import (
	"testing"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/store"
)

func TestGuard(t *testing.T) {
	cfg := parse(t, `
[policy]
guard_labels = ["feature"]
[policy.roles.worker]
guarded = true
[policy.roles.plain]
deny = ["done"]
`)
	feature := store.Item{ID: 7, Status: "open", Labels: []string{"feature", "x"}}
	plain := store.Item{ID: 8, Status: "open", Labels: []string{"x"}}
	closed := store.Item{ID: 9, Status: "done", Labels: []string{"feature"}}
	type c struct {
		role, op string
		it       store.Item
		review   bool
		refused  bool
	}
	for i, tc := range []c{
		{"worker", config.OpEdit, feature, true, false},
		{"worker", config.OpEdit, feature, false, true},
		{"worker", config.OpDone, feature, false, true},
		{"worker", config.OpCancel, feature, false, true},
		{"worker", config.OpReopen, closed, false, true},
		{"worker", config.OpEdit, closed, true, true},
		{"worker", config.OpComment, feature, false, false},
		{"worker", config.OpEdit, plain, false, false},
		{"worker", config.OpDone, plain, false, false},
		{"lead", config.OpDone, feature, false, false},  // not listed
		{"plain", config.OpEdit, feature, false, false}, // listed, not guarded
	} {
		err := CheckItem(cfg, tc.role, tc.op, tc.it, tc.review)
		if (err != nil) != tc.refused || (err != nil && errs.CodeOf(err) != errs.Policy) {
			t.Errorf("case %d (%s %s item %d): %v", i, tc.role, tc.op, tc.it.ID, err)
		}
	}
	if CheckLabels(cfg, "worker", []string{"a", "feature"}) == nil || CheckLabels(cfg, "worker", []string{"a"}) != nil ||
		CheckLabels(cfg, "lead", []string{"feature"}) != nil {
		t.Error("CheckLabels")
	}
}
