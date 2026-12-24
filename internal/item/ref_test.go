package item

import "testing"

func TestRef(t *testing.T) {
	if got := Ref(1234); got != "atask-1234" {
		t.Errorf("Ref(1234) = %q", got)
	}
}

func TestParseRef(t *testing.T) {
	for in, want := range map[string]int64{
		"12": 12, "atask-12": 12, "ATASK-12": 12, "Atask-12": 12, "#12": 12, " atask-1234 ": 1234,
	} {
		if got, ok := ParseRef(in); !ok || got != want {
			t.Errorf("ParseRef(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "0", "-1", "+1", "atask-", "atask-0", "atask--1", "atask-+1", "atask-x", "#", "#atask-1", "atask-#1", "pr-1", "12a", "atask12"} {
		if got, ok := ParseRef(in); ok {
			t.Errorf("ParseRef(%q) = %d, want an error", in, got)
		}
	}
}
