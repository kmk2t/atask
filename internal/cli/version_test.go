package cli

import "testing"

func TestModuleVersion(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"v0.1.2", "v0.1.2"},
		{"v0.1.2-0.20261207000000-abcdef123456+dirty", "v0.1.2-0.20261207000000-abcdef123456+dirty"},
		{"(devel)", "dev"},
		{"", "dev"},
	} {
		if got := moduleVersion(c.in, "dev"); got != c.want {
			t.Errorf("moduleVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestBuildVersionPrefersLdflags(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "abc1234"
	if got := buildVersion(); got != "abc1234" {
		t.Fatalf("buildVersion = %q, want the ldflags value", got)
	}
}
