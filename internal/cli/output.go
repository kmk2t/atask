package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// tsvEscaper keeps every record on one line: backslash, tab, newline and
// carriage return are written as \\, \t, \n and \r.
var tsvEscaper = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`)

func writeTSV(w io.Writer, fields ...string) {
	for i, f := range fields {
		fields[i] = tsvEscaper.Replace(f)
	}
	io.WriteString(w, strings.Join(fields, "\t")+"\n")
}

// itemRow is the tsv form of an item. The columns are fixed:
// id status priority title assignee labels thread created_at updated_at closed_at;
// what was added later (extraRow) comes at the end of a line.
func itemRow(it store.Item) []string {
	return []string{strconv.FormatInt(it.ID, 10), it.Status, strconv.Itoa(it.Priority), it.Title, it.Assignee,
		strings.Join(it.Labels, ","), it.Thread, it.CreatedAt, it.UpdatedAt, deref(it.ClosedAt)}
}

func extraRow(it store.Item) []string { return []string{it.Due, store.JoinLinks(it.Links)} }

// titleWidth is where the list cuts a title, in characters.
const titleWidth = 60

func itemLine(it store.Item, withThread bool) string {
	prio := ""
	if it.Priority > 0 {
		prio = "P" + strconv.Itoa(it.Priority)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-10s %-2s ", item.Ref(it.ID), prio)
	if it.Status != config.StatusOpen {
		b.WriteString("[" + it.Status + "] ")
	}
	title := []rune(it.Title)
	if len(title) > titleWidth {
		title = append(title[:titleWidth], '…')
	}
	b.WriteString(string(title))
	for _, l := range it.Labels {
		b.WriteString(" +" + l)
	}
	if it.Due != "" {
		b.WriteString(" due:" + it.Due)
	}
	if it.Assignee != "" {
		b.WriteString(" @" + it.Assignee)
	}
	if withThread && it.Thread != "" {
		b.WriteString(" (" + it.Thread + ")")
	}
	return b.String()
}
