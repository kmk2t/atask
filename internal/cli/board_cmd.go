package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

const boardUsage = "board [-l a,b] [--all]"

func cmdBoard(c *ctx, args []string) error {
	fs := c.flags("board")
	labelArgs := listVar(fs, "only items with every one of these labels", "l", "label")
	all := fs.Bool("all", false, "list the open items nobody is assigned to as well (text output)")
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
		for _, s := range b.Sections {
			for _, g := range s.Groups {
				for _, it := range g.Items {
					writeTSV(c.stdout, append([]string{s.Key, g.Assignee}, itemRow(it)...)...)
				}
			}
		}
		for _, it := range b.Unassigned {
			writeTSV(c.stdout, append([]string{config.WhoNobody, ""}, itemRow(it)...)...)
		}
		return nil
	}
	writeBoard(c, b, *all)
	return nil
}

func writeBoard(c *ctx, b item.Board, all bool) {
	w := c.stdout
	for i, s := range b.Sections {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s: %d\n", s.Title, s.Count)
		if s.Key == item.SectionPeople && len(b.People) == 0 {
			fmt.Fprintln(w, `  (no people in config.toml: [assignees] people = ["<name>"] says whose items wait for a person)`)
			continue
		}
		if len(s.Groups) == 0 {
			fmt.Fprintln(w, "  nothing")
			continue
		}
		for _, g := range s.Groups {
			name := g.Assignee
			if name == "" {
				name = "(no assignee)"
			}
			fmt.Fprintf(w, "  %s: %d\n", name, len(g.Items))
			for _, it := range g.Items {
				fmt.Fprintln(w, "    "+boardLine(it))
			}
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Not assigned: %d open\n", len(b.Unassigned))
	if all {
		for _, it := range b.Unassigned {
			fmt.Fprintln(w, "  "+boardLine(it))
		}
	} else if len(b.Unassigned) > 0 {
		fmt.Fprintln(w, "  (list them: atask board --all, or atask ls --who nobody)")
	}
	if len(b.Parked) > 0 {
		parts := make([]string, len(b.Parked))
		names := make([]string, len(b.Parked))
		for i, p := range b.Parked {
			parts[i] = p.Status + " " + strconv.Itoa(p.Count)
			names[i] = p.Status
		}
		fmt.Fprintf(w, "Put aside: %s (atask ls -s %s)\n", strings.Join(parts, ", "), strings.Join(names, ","))
	}
}

func boardLine(it store.Item) string {
	it.Assignee = ""
	return itemLine(it, true)
}
