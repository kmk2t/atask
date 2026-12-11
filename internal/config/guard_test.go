package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestGuardPolicy(t *testing.T) {
	cfg := Default()
	if err := Parse(`
[policy]
guard_labels = ["feature", "feature", "plan"]

[policy.roles.worker]
deny = ["add"]
guarded = true

[policy.roles.lead]
deny = []
`, &cfg); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Policy.GuardLabels, ","); got != "feature,plan" {
		t.Errorf("guard_labels = %q", got)
	}
	if !cfg.Policy.Roles["worker"].Guarded || cfg.Policy.Roles["lead"].Guarded {
		t.Errorf("roles = %+v", cfg.Policy.Roles)
	}
	back := Default()
	if err := Parse(cfg.Encode(), &back); err != nil {
		t.Fatalf("%v\n%s", err, cfg.Encode())
	}
	if !reflect.DeepEqual(cfg, back) {
		t.Fatalf("round trip differs:\n%+v\n%+v\n%s", cfg, back, cfg.Encode())
	}
	if def := Default(); len(def.Policy.GuardLabels) != 0 || strings.Contains(def.Encode(), "guard") {
		t.Errorf("default has a guard: %+v", def.Policy)
	}
}
