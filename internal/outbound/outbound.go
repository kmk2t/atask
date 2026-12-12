// Package outbound finds local work information in text that is meant to go
// outside (a report pasted into a GitHub pull request, an issue, a document):
// atask item numbers, #N references, thread names, the report labels such as
// [done], the words and patterns of [outbound] in config.toml, and the words
// of the local file that [outbound] always_words_file names.
//
// The rules are the ones of the agent plugin's outbound guard
// (plugins/atask/lib/outbound.sh, ob_find), with one difference: text checked
// here has no target repository, so every #N is refused and has to be written
// as a URL.
package outbound

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kmk2t/atask/internal/config"
)

// Kinds of what is found, in the order a message lists them.
const (
	KindItem   = "item"
	KindRef    = "ref"
	KindThread = "thread"
	KindLabel  = "label"
	KindWord   = "word"
	// KindAlways is a word of the always-words file. Its Text says where the
	// word is in the file ("line 3"), never the word itself.
	KindAlways = "always"
)

var kindOrder = []string{KindItem, KindRef, KindThread, KindLabel, KindWord, KindAlways}

// Hit is one thing found.
type Hit struct {
	Kind string
	Text string
}

// Rules are what Find looks for.
type Rules struct {
	threads  []string
	labels   []string // [post] names, matched as [name]
	words    []string // as written in the config
	lwords   []string // the same in lower case (ASCII)
	patterns []*regexp.Regexp
	always   []alwaysWord
}

// alwaysWord is one word of the always-words file (folded) and its line.
type alwaysWord struct {
	line int
	word string
}

// New makes the rules from the config and the threads to look for. A thread is
// looked for only when it is a composite name (repo__task, a/b, a:b), as the
// plugin does: a plain word would match ordinary text.
func New(cfg config.Config, threads ...string) Rules {
	r := Rules{labels: cfg.PresetNames()}
	for _, t := range threads {
		if strings.Contains(t, "__") || strings.ContainsAny(t, "/:") {
			r.threads = append(r.threads, t)
		}
	}
	for _, w := range cfg.Outbound.Words {
		if w != "" {
			r.words = append(r.words, w)
			r.lwords = append(r.lwords, asciiLower(w))
		}
	}
	for _, p := range cfg.Outbound.Patterns {
		// POSIX first: awk matches leftmost-longest. The config check makes
		// sure every pattern compiles in Go; Compile is the fallback.
		re, err := regexp.CompilePOSIX(p)
		if err != nil {
			if re, err = regexp.Compile(p); err != nil {
				continue
			}
		}
		r.patterns = append(r.patterns, re)
	}
	r.always = readAlways(cfg.Outbound.AlwaysWordsFile)
	return r
}

// readAlways reads the always-words file: one word per line, blank lines and
// lines that start with "#" left out, spaces around a word dropped. A file
// that cannot be read adds nothing, as in the plugin.
func readAlways(path string) []alwaysWord {
	if path == "" {
		return nil
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(home, rest)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var words []alwaysWord
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		w := strings.Trim(sc.Text(), " \t\r")
		if w == "" || strings.HasPrefix(w, "#") {
			continue
		}
		words = append(words, alwaysWord{n, fold(w)})
	}
	return words
}

// fold makes text comparable with the always-words: full-width ASCII
// (U+FF01 to U+FF5E) becomes ASCII, then ASCII letters become lower case.
// Kana and kanji stay as written.
func fold(s string) string {
	return asciiLower(strings.Map(func(r rune) rune {
		if 0xFF01 <= r && r <= 0xFF5E {
			return r - 0xFEE0
		}
		return r
	}, s))
}

var (
	itemRe = longest(`[^a-z0-9_-]atask(-|[ \t]*(の[ \t]*)?((項目|番号|item|no\.?)[ \t]*)?(#|＃)?[ \t]*)[0-9]+`)
	xrefRe = longest(`[^A-Za-z0-9_./-][A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+(#|＃)[0-9]+`)
	brefRe = longest(`[^A-Za-z0-9_&/#](#|＃)[0-9]+`)
)

func longest(expr string) *regexp.Regexp {
	re := regexp.MustCompile(expr)
	re.Longest()
	return re
}

// Find returns what the text carries, each found string once, in the order
// found.
func (r Rules) Find(text string) []Hit {
	var hits []Hit
	seen := map[Hit]bool{}
	add := func(kind, s string) {
		h := Hit{kind, s}
		if !seen[h] {
			seen[h] = true
			hits = append(hits, h)
		}
	}
	for _, raw := range strings.Split(text, "\n") {
		line := " " + strings.TrimSuffix(raw, "\r") + " "
		low := asciiLower(line)
		masked := []byte(line)
		for _, m := range matches(itemRe, low, func(start, end int) bool {
			// a version or a file name (atask-12x, atask 0.5, atask-20260102.db),
			// or a GitHub reference to a repository named atask (owner/atask#12)
			return end < len(low) && isWord(low[end]) ||
				strings.HasPrefix(low[end:], ".") && end+1 < len(low) && (isDigit(low[end+1]) || 'a' <= low[end+1] && low[end+1] <= 'z') ||
				low[start-1] == '/' && (strings.HasPrefix(low[start:], "atask#") || strings.HasPrefix(low[start:], "atask＃"))
		}) {
			add(KindItem, line[m[0]:m[1]])
			for i := m[0]; i < m[1]; i++ {
				masked[i] = ' '
			}
		}
		ms := string(masked)
		refEnd := func(_, end int) bool { return end < len(ms) && isWord(ms[end]) }
		for _, re := range []*regexp.Regexp{xrefRe, brefRe} {
			for _, m := range matches(re, ms, refEnd) {
				add(KindRef, ms[m[0]:m[1]])
			}
		}
		for _, t := range r.threads {
			if strings.Contains(line, t) {
				add(KindThread, t)
			}
		}
		for _, l := range r.labels {
			if strings.Contains(line, "["+l+"]") {
				add(KindLabel, "["+l+"]")
			}
		}
		for i, w := range r.lwords {
			if strings.Contains(low, w) {
				add(KindWord, r.words[i])
			}
		}
		for _, re := range r.patterns {
			if m := re.FindString(line); m != "" {
				add(KindWord, m)
			}
		}
		if len(r.always) > 0 {
			folded := fold(line)
			for _, w := range r.always {
				if strings.Contains(folded, w.word) {
					add(KindAlways, fmt.Sprintf("line %d", w.line))
				}
			}
		}
	}
	return hits
}

// matches finds the matches of re in s, leaving out those skip rejects (it
// is given where the match starts and ends). re starts with one boundary
// character, which may take several bytes ("（"); the spans start after it.
func matches(re *regexp.Regexp, s string, skip func(start, end int) bool) [][]int {
	var out [][]int
	for off := 0; off < len(s); {
		m := re.FindStringIndex(s[off:])
		if m == nil {
			break
		}
		_, size := utf8.DecodeRuneInString(s[off+m[0]:])
		start, end := off+m[0]+size, off+m[1]
		if !skip(start, end) {
			out = append(out, []int{start, end})
		}
		off = start
	}
	return out
}

var what = map[string][2]string{
	KindItem:   {"atask item number", "remove it and say what the work is in plain words"},
	KindRef:    {"#number", "write a GitHub issue or pull request as its URL (https://github.com/<owner>/<repo>/pull/<n>); remove atask item numbers"},
	KindThread: {"atask thread name", "remove it"},
	KindLabel:  {"atask report label", "say it in plain words (what was decided, what is done)"},
	KindWord:   {"local word from [outbound] in the atask config", "remove it, or use a general word (a relative path inside the repository for a path)"},
	KindAlways: {"word from the file of [outbound] always_words_file (the word itself is not shown)", "remove it or say it in general terms (a role instead of a name)"},
}

// Describe lists the hits by kind, one line each: what was found and how to
// rewrite it.
func Describe(hits []Hit) string {
	byKind := map[string][]string{}
	for _, h := range hits {
		s := fmt.Sprintf("%q", h.Text)
		if h.Kind == KindAlways {
			s = h.Text
		}
		byKind[h.Kind] = append(byKind[h.Kind], s)
	}
	var b strings.Builder
	for _, k := range kindOrder {
		if found := byKind[k]; len(found) > 0 {
			fmt.Fprintf(&b, "\n- %s: %s -> %s", what[k][0], strings.Join(found, ", "), what[k][1])
		}
	}
	return strings.TrimPrefix(b.String(), "\n")
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isWord(c byte) bool {
	return isDigit(c) || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
}
