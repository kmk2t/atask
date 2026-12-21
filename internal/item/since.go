package item

import "time"

// ValidSince reports whether s is a time that atask ls --since (and the web
// page) takes: yyyy-MM-dd, or an ISO 8601 time with or without the offset.
// Times are compared as strings, so a prefix of the stored time works.
func ValidSince(s string) bool {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02T15:04:05-07:00"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}
