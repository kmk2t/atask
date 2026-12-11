package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// legacySections are the sections of 0.x that this version skips on purpose.
var legacySections = []string{"ticket", "history", "import", "messages", "inbox"}

// unknownKeys turns the keys the decoder did not use into warnings. 0.x
// sections are not reported; any other key is a typo or a setting this
// version does not have, and is ignored.
func unknownKeys(keys []toml.Key) []string {
	var out []string
	var reported []toml.Key
	for _, k := range keys {
		if contains(legacySections, k[0]) {
			continue
		}
		// Undecoded lists the keys below an unknown table too; the table
		// is enough.
		if n := len(reported); n > 0 && len(k) > len(reported[n-1]) && contains([]string{reported[n-1].String()}, k[:len(reported[n-1])].String()) {
			continue
		}
		reported = append(reported, k)
		out = append(out, fmt.Sprintf("unknown config key %q is ignored", k.String()))
	}
	return out
}

// SimilarRole returns the configured role that role is probably a typo of
// (one or two edits away; role itself is not configured), or "". A role that
// is not configured is not an error (it has no limits), so only a near miss
// is worth a warning.
func (c Config) SimilarRole(role string) string {
	if _, ok := c.Policy.Roles[role]; ok || role == c.Identity.DefaultRole {
		return ""
	}
	best, bestDist := "", 3
	for _, name := range sortedRoles(c.Policy.Roles) {
		if d := editDistance(role, name); d < bestDist {
			best, bestDist = name, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
