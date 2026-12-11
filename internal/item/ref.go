package item

import (
	"strconv"
	"strings"
)

const RefPrefix = "atask-"

// legacyRefPrefix is read until scripts and notes stop writing #12; it is never written.
const legacyRefPrefix = "#"

func Ref(id int64) string { return RefPrefix + strconv.FormatInt(id, 10) }

func ParseRef(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if len(s) > len(RefPrefix) && strings.EqualFold(s[:len(RefPrefix)], RefPrefix) {
		s = s[len(RefPrefix):]
	} else {
		s = strings.TrimPrefix(s, legacyRefPrefix)
	}
	if s == "" || s[0] < '0' || s[0] > '9' {
		return 0, false
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}
