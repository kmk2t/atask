package qr

import (
	"flag"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden")

const lanURL = "http://192.168.1.23:7362/?t=AbCdEfGhIjKlMnOpQrStUv"

func text(c *Code) string {
	var b strings.Builder
	for _, row := range c.Modules {
		for _, d := range row {
			if d {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestGolden(t *testing.T) {
	c, err := Encode([]byte(lanURL))
	if err != nil {
		t.Fatal(err)
	}
	got := text(c)
	const path = "testdata/lan-url.golden"
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("the code changed (go test ./internal/qr -update rewrites it; read the new one back with a QR reader first):\n%s", got)
	}
}

func TestVersions(t *testing.T) {
	for _, tc := range []struct{ n, version int }{
		{1, 1}, {14, 1}, {15, 2}, {26, 2}, {42, 3}, {62, 4}, {63, 5}, {180, 9}, {181, 10}, {MaxBytes, 10},
	} {
		c, err := Encode([]byte(strings.Repeat("a", tc.n)))
		if err != nil {
			t.Fatalf("%d bytes: %v", tc.n, err)
		}
		if c.Version != tc.version || c.Size() != 17+4*tc.version {
			t.Errorf("%d bytes: version %d size %d, want version %d", tc.n, c.Version, c.Size(), tc.version)
		}
	}
	if _, err := Encode([]byte(strings.Repeat("a", MaxBytes+1))); err == nil {
		t.Fatal("no error for a text that does not fit")
	}
}

func TestFinderPatterns(t *testing.T) {
	c, _ := Encode([]byte(lanURL))
	n := c.Size()
	for _, o := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
		for y := range 7 {
			for x := range 7 {
				ring := max(abs(x-3), abs(y-3))
				if want := ring != 2; c.Modules[o[1]+y][o[0]+x] != want {
					t.Fatalf("finder at %v: module %d,%d is %v", o, x, y, !want)
				}
			}
		}
	}
	if !c.Modules[n-8][8] {
		t.Fatal("the dark module is light")
	}
}

func TestTerminal(t *testing.T) {
	c, _ := Encode([]byte("a"))
	out := c.Terminal(2)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if want := (c.Size() + 4 + 1) / 2; len(lines) != want {
		t.Fatalf("%d lines, want %d", len(lines), want)
	}
	var bodies []string
	for _, l := range lines {
		if !strings.HasPrefix(l, "\x1b[30;107m") || !strings.HasSuffix(l, "\x1b[0m") {
			t.Fatalf("line without the colours: %q", l)
		}
		body := strings.TrimSuffix(strings.TrimPrefix(l, "\x1b[30;107m"), "\x1b[0m")
		if n := len([]rune(body)); n != c.Size()+4 {
			t.Fatalf("line of %d columns", n)
		}
		bodies = append(bodies, body)
	}
	if strings.TrimSpace(bodies[0]) != "" || !strings.HasPrefix(bodies[1], "  █▀▀▀▀▀█ ") {
		t.Fatalf("%q", out)
	}
}
