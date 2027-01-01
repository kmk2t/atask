package cli

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/item"
)

const boardUsage = "board [-l a,b] [--all]"

func cmdBoard(c *ctx, args []string) error {
	fs := c.flags("board")
	labelArgs := listVar(fs, "only items with every one of these labels", "l", "label")
	all := fs.Bool("all", false, "list the open items nobody has as well (text; tsv and json always have them)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usage("board", "board takes no positional arguments")
	}
	labels, err := item.ParseLabels(*labelArgs)
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	b, err := item.LoadBoard(context.Background(), c.st, c.cfg, labels)
	if err != nil {
		return err
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, b)
	case "tsv":
		// section, assignee, then the columns of atask ls --format tsv
		for _, s := range b.Sections {
			for _, g := range s.Groups {
				for _, it := range g.Items {
					writeTSV(c.stdout, slices.Concat([]string{s.Key, g.Assignee}, itemRow(it.Item()), extraRow(it.Item()))...)
				}
			}
		}
		for _, it := range b.NotAssigned {
			writeTSV(c.stdout, slices.Concat([]string{"not-assigned", ""}, itemRow(it.Item()), extraRow(it.Item()))...)
		}
		return nil
	}
	c.printBoard(b, *all)
	return nil
}

func (c *ctx) printBoard(b item.Board, all bool) {
	w := c.stdout
	for _, s := range b.Sections {
		fmt.Fprintf(w, "## %s: %d\n", s.Title, s.Count)
		if s.Key == item.SectionPeople && len(b.People) == 0 {
			fmt.Fprintln(w, `  No person in [assignees]: give a name kind = "person" in config.toml to see the items that wait for people here.`)
			continue
		}
		if len(s.Groups) == 0 {
			fmt.Fprintln(w, "  Nothing.")
			continue
		}
		for _, g := range s.Groups {
			name := g.Assignee
			switch {
			case name == "":
				name = "(nobody)"
			case g.Person:
				name += " [person]"
			case !g.Allowed:
				name += " [not in [assignees]]"
			}
			fmt.Fprintf(w, "  %s: %d\n", name, len(g.Items))
			for _, it := range g.Items {
				fmt.Fprintln(w, "    "+boardLine(it))
			}
		}
	}
	if all {
		fmt.Fprintf(w, "## Not assigned: %d\n", len(b.NotAssigned))
		if len(b.NotAssigned) == 0 {
			fmt.Fprintln(w, "  Nothing.")
		}
		for _, it := range b.NotAssigned {
			fmt.Fprintln(w, "  "+boardLine(it))
		}
	} else {
		fmt.Fprintf(w, "## Not assigned: %d (open items nobody has taken yet; --all lists them)\n", len(b.NotAssigned))
	}
	if len(b.Parked) > 0 {
		parts := make([]string, len(b.Parked))
		names := make([]string, len(b.Parked))
		for i, p := range b.Parked {
			parts[i] = p.Status + " " + strconv.Itoa(p.Count)
			names[i] = p.Status
		}
		fmt.Fprintf(w, "## Put aside: %s (atask ls -s %s)\n", strings.Join(parts, ", "), strings.Join(names, ","))
	}
}

// boardLine is the atask ls line of an item, without the assignee (the group
// says it).
func boardLine(b item.BoardItem) string {
	it := b.Item()
	it.Assignee = ""
	return itemLine(it, true)
}
