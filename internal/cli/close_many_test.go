package cli

import (
	"strings"
	"testing"
)

func TestCloseSeveral(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	for _, title := range []string{"a", "b", "c", "d"} {
		h.mustRun("add", title)
	}

	if out := h.mustRun("done", "1", "atask-2", "1", "-m", "merged"); out != "1\n2\n" {
		t.Errorf("done 1 2 1: %q", out)
	}
	for _, n := range []string{"1", "2"} {
		if got := h.mustRun("show", n); !strings.Contains(got, "[done]") || strings.Count(got, "merged") != 1 {
			t.Errorf("show %s:\n%s", n, got)
		}
	}

	out, errOut, code := h.run("", nil, "cancel", "3", "99", "4", "-m", "no longer needed")
	if code != 2 || out != "3\n4\n" {
		t.Errorf("cancel 3 99 4: exit %d, stdout %q", code, out)
	}
	for _, want := range []string{"atask: atask-99: ", "atask: not closed: atask-99 (1 of 3)"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	if got := h.mustRun("show", "4"); !strings.Contains(got, "[cancelled]") {
		t.Errorf("show 4:\n%s", got)
	}

	h.mustRun("add", "e")
	h.fails(1, nil, "done", "5", "x")
	if got := h.mustRun("show", "5"); !strings.Contains(got, "[open]") {
		t.Errorf("show 5:\n%s", got)
	}
}
