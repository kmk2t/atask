package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/migrate"
	"github.com/kmk2t/atask/internal/store"
)

// migrate [--apply]: move a 0.x database (todos, inbox entries, tickets) to
// items and comments. Without --apply it only reads and prints the numbers.
func cmdMigrate(c *ctx, args []string) error {
	fs := c.flags("migrate")
	apply := fs.Bool("apply", false, "move it (in one transaction)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usage("migrate", "migrate takes no positional arguments")
	}
	if err := c.loadConfig(); err != nil {
		return err
	}
	if *apply && c.shadow != nil {
		return c.shadow
	}
	bg := context.Background()
	path := c.ws.DB

	// Nothing to move: no database yet, or one that is already current.
	if st, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || (err == nil && st.Size() == 0) {
		return c.nothingToMigrate("there is no database at " + path)
	} else if err != nil {
		return err
	}
	v, tables, err := store.FileVersion(bg, path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	if v == store.SchemaVersion || (v == 0 && tables == 0) {
		return c.nothingToMigrate("the database is already in the current format")
	}
	ve := &store.VersionError{Version: v}
	if !ve.Old() {
		return errs.New(errs.Usage, "use a newer atask, or another database (--db)", "%s", ve)
	}
	if !ve.ZeroX() {
		return c.upgrade(path, *apply)
	}

	opt := migrate.Options{Config: c.cfg, Author: c.cfg.Identity.DefaultRole, Loc: c.app.Now().Location()}
	if !*apply {
		old, err := store.ReadOld(bg, path)
		if err != nil {
			return err
		}
		plan, err := migrate.Build(old, opt)
		if err != nil {
			return err
		}
		return c.printPlan(plan, false)
	}

	var plan migrate.Plan
	moved, err := store.MigrateV5(bg, path, func(old store.OldData) ([]store.Item, []store.Comment, error) {
		var err error
		plan, err = migrate.Build(old, opt)
		return plan.Items, plan.Comments, err
	})
	if err != nil {
		return fmt.Errorf("migrate: nothing was changed: %w", err)
	}
	if !moved {
		return c.nothingToMigrate("the database is already in the current format")
	}
	return c.printPlan(plan, true)
}

// upgradeChanges are what each step from schema 5 changes, by the version
// it reaches.
var upgradeChanges = []struct {
	to   int
	text string
}{
	{6, "items.status: the check for the five built-in statuses is lifted, so the statuses of [status] in config.toml can be written"},
	{6, "label_names: created, empty (labels registered with a description)"},
	{7, "items.report: added, empty on every item (what was done, written with atask report)"},
	{8, "items.due and items.links: added, empty on every item (a due date and web links, written with atask add / edit)"},
}

func changesFrom(v int) []string {
	out := []string{}
	for _, ch := range upgradeChanges {
		if ch.to > v {
			out = append(out, ch.text)
		}
	}
	return out
}

// upgrade moves a database of schema 5 to 7 (an earlier 1.x atask).
func (c *ctx) upgrade(path string, apply bool) error {
	bg := context.Background()
	if !apply {
		sum, err := store.ReadUpgrade(bg, path)
		if err != nil {
			return err
		}
		return c.printUpgrade(sum, false)
	}
	sum, moved, err := store.Upgrade(bg, path)
	if err != nil {
		return fmt.Errorf("migrate: nothing was changed: %w", err)
	}
	if !moved {
		return c.nothingToMigrate("the database is already in the current format")
	}
	return c.printUpgrade(sum, true)
}

func (c *ctx) printUpgrade(sum store.UpgradeSummary, applied bool) error {
	changes := changesFrom(sum.From)
	if c.format == "json" {
		out := map[string]any{
			"migrated":     applied,
			"from_version": sum.From,
			"to_version":   store.SchemaVersion,
			"items":        sum.Items,
			"comments":     sum.Comments,
			"status":       sum.Statuses,
			"changes":      changes,
		}
		return writeJSON(c.stdout, out)
	}
	if c.format == "tsv" {
		rows := [][]string{
			{"migrated", strconv.FormatBool(applied)},
			{"from_version", strconv.Itoa(sum.From)},
			{"to_version", strconv.Itoa(store.SchemaVersion)},
			{"items", strconv.Itoa(sum.Items)},
			{"comments", strconv.Itoa(sum.Comments)},
		}
		for _, s := range config.BuiltinStatuses {
			rows = append(rows, []string{"status_" + s, strconv.Itoa(sum.Statuses[s])})
		}
		for _, r := range rows {
			writeTSV(c.stdout, r...)
		}
		return nil
	}
	w := c.stdout
	verb := "would change"
	if applied {
		verb = "changed"
	}
	fmt.Fprintf(w, "schema version %d: what moving the database to version %d %s\n", sum.From, store.SchemaVersion, verb)
	var parts []string
	for _, s := range config.BuiltinStatuses {
		parts = append(parts, s+" "+strconv.Itoa(sum.Statuses[s]))
	}
	fmt.Fprintf(w, "  items      %5d  kept with their numbers: %s\n", sum.Items, strings.Join(parts, ", "))
	fmt.Fprintf(w, "  comments   %5d  kept\n", sum.Comments)
	for _, ch := range changes {
		fmt.Fprintf(w, "  - %s\n", ch)
	}
	if applied {
		fmt.Fprintf(w, "migrated: the database is now schema version %d (an atask that uses version %d cannot open it)\n", store.SchemaVersion, sum.From)
		return nil
	}
	fmt.Fprintf(w, "afterwards an atask that uses version %d cannot open the database\n", sum.From)
	fmt.Fprintln(w, "nothing was written; to move the data: atask migrate --apply")
	return nil
}

func (c *ctx) nothingToMigrate(why string) error {
	switch c.format {
	case "json":
		return writeJSON(c.stdout, map[string]any{"migrated": false, "reason": why})
	case "tsv":
		writeTSV(c.stdout, "migrated", "false")
	default:
		fmt.Fprintf(c.stdout, "nothing to migrate: %s\n", why)
	}
	return nil
}

// printPlan prints what was (applied) or would be moved.
func (c *ctx) printPlan(p migrate.Plan, applied bool) error {
	counts := p.StatusCounts()
	ticketFirst, ticketLast := p.TicketRange()
	keepFirst, keepLast := p.KeepRange()
	if c.format == "json" {
		out := map[string]any{
			"migrated":                      applied,
			"from_version":                  p.Version,
			"to_version":                    store.SchemaVersion,
			"todos":                         p.Todos,
			"entries":                       p.Entries,
			"entry_offset":                  p.Offset,
			"tickets":                       p.Tickets,
			"keep_open":                     p.Keeps,
			"items":                         len(p.Items),
			"comments":                      p.Notes,
			"status":                        counts,
			"open_entries_without_assignee": p.NoOwner,
			"changed_threads":               orEmpty(p.Changed),
			"threads_no_items":              orEmpty(p.Emptied),
		}
		return writeJSON(c.stdout, out)
	}
	if c.format == "tsv" {
		rows := [][]string{
			{"migrated", strconv.FormatBool(applied)},
			{"from_version", strconv.Itoa(p.Version)},
			{"todos", strconv.Itoa(p.Todos)},
			{"entries", strconv.Itoa(p.Entries)},
			{"entry_offset", strconv.FormatInt(p.Offset, 10)},
			{"tickets", strconv.Itoa(p.Tickets)},
			{"keep_open", strconv.Itoa(p.Keeps)},
			{"items", strconv.Itoa(len(p.Items))},
			{"comments", strconv.Itoa(p.Notes)},
		}
		for _, s := range config.BuiltinStatuses {
			rows = append(rows, []string{"status_" + s, strconv.Itoa(counts[s])})
		}
		rows = append(rows,
			[]string{"open_entries_without_assignee", strconv.Itoa(p.NoOwner)},
			[]string{"changed_threads", strings.Join(p.Changed, ",")},
			[]string{"threads_no_items", strings.Join(p.Emptied, ",")})
		for _, r := range rows {
			writeTSV(c.stdout, r...)
		}
		return nil
	}

	w := c.stdout
	verb := "would become"
	if applied {
		verb = "became"
	}
	fmt.Fprintf(w, "Old database (schema version %d): what %s items and comments\n", p.Version, verb)
	fmt.Fprintf(w, "  todos      %5d  numbers kept\n", p.Todos)
	fmt.Fprintf(w, "  entries    %5d  numbers + %d\n", p.Entries, p.Offset)
	fmt.Fprintf(w, "  tickets    %5d%s\n", p.Tickets, numberRange(p.Tickets, ticketFirst, ticketLast))
	fmt.Fprintf(w, "  keep-open  %5d%s\n", p.Keeps, numberRange(p.Keeps, keepFirst, keepLast))
	var parts []string
	for _, s := range config.BuiltinStatuses {
		parts = append(parts, s+" "+strconv.Itoa(counts[s]))
	}
	fmt.Fprintf(w, "  items      %5d  %s\n", len(p.Items), strings.Join(parts, ", "))
	fmt.Fprintf(w, "  comments   %5d  from closing notes\n", p.Notes)
	if p.NoOwner > 0 && applied {
		fmt.Fprintf(w, "open entries left without an assignee: %d ([post] names nobody for them); to give them one: atask edit <n> -a <who>\n", p.NoOwner)
	} else if p.NoOwner > 0 {
		fmt.Fprintf(w, "open entries that would get no assignee: %d ([post] names nobody for them)\n", p.NoOwner)
		fmt.Fprintln(w, `  (to say whose turn they are, write [post] with assignee = "<who>" in config.toml before --apply,`)
		fmt.Fprintln(w, "   or use atask edit <n> -a <who> afterwards)")
	}
	if len(p.Changed) == 0 {
		fmt.Fprintln(w, "awaiting, counts, open-count and keep answer as before for every thread")
	} else {
		fmt.Fprintf(w, "awaiting, counts, open-count or keep answer differently for %d thread(s): %s\n",
			len(p.Changed), strings.Join(p.Changed, ", "))
		fmt.Fprintln(w, "  (a waiting todo, a ticket in review or a labelled todo shares the thread; they count as items of it now)")
	}
	if len(p.Emptied) > 0 {
		fmt.Fprintf(w, "%d thread(s) without entries, todos, tickets or keep-open are not kept: %s\n",
			len(p.Emptied), strings.Join(p.Emptied, ", "))
	}
	if applied {
		fmt.Fprintf(w, "migrated: the database is now schema version %d\n", store.SchemaVersion)
		return nil
	}
	fmt.Fprintln(w, "nothing was written; to move the data: atask migrate --apply")
	return nil
}

func numberRange(n int, first, last int64) string {
	switch {
	case n == 0:
		return ""
	case n == 1:
		return fmt.Sprintf("  number %d", first)
	}
	return fmt.Sprintf("  numbers %d–%d", first, last)
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
