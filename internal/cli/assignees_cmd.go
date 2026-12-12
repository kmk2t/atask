package cli

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
)

const assigneesUsage = "assignees [rename <from> <to> [--apply]]"

// assigneeRow is one line of `atask assignees`: a fixed name, a shape, or a
// name in use. Items counts the unfinished items, All every item.
type assigneeRow struct {
	Name  string `json:"name,omitempty"`
	Shape string `json:"shape,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Desc  string `json:"desc,omitempty"`
	Items int    `json:"items"`
	All   int    `json:"all"`
}

type assigneesList struct {
	// Listed is false when config.toml has no [assignees]: Names are then
	// the names in use, and any name may be used.
	Listed     bool          `json:"listed"`
	HowToAdd   string        `json:"how_to_add"`
	Names      []assigneeRow `json:"names"`
	Shapes     []assigneeRow `json:"shapes"`
	Nobody     assigneeRow   `json:"nobody"`
	NotAllowed []assigneeRow `json:"not_allowed"`
}

func cmdAssignees(c *ctx, args []string) error {
	fs := c.flags("assignees")
	apply := fs.Bool("apply", false, "with rename: change the items (in one transaction; updated_at is kept)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	sub := ""
	if len(pos) > 0 {
		sub = pos[0]
	}
	switch sub {
	case "":
		if *apply {
			return usage("assignees", "--apply goes with assignees rename")
		}
		return c.assigneesList()
	case "rename":
		if len(pos) != 3 {
			return usage("assignees", "expected: atask assignees rename <from> <to> [--apply]")
		}
		return c.assigneesRename(pos[1], pos[2], *apply)
	}
	return usage("assignees", fmt.Sprintf("unknown assignees command %q (rename)", sub))
}

func (c *ctx) assigneesList() error {
	if err := c.open(); err != nil {
		return err
	}
	uses, err := c.st.AssigneeUses(context.Background())
	if err != nil {
		return err
	}
	l := assigneesList{Names: []assigneeRow{}, Shapes: []assigneeRow{}, NotAllowed: []assigneeRow{}}
	u := uses[""]
	l.Nobody = assigneeRow{Items: u.Open, All: u.All}
	inUse := make([]string, 0, len(uses))
	for name := range uses {
		if name != "" {
			inUse = append(inUse, name)
		}
	}
	sort.Strings(inUse)
	if a := c.cfg.Assignees; a != nil {
		l.Listed, l.HowToAdd = true, a.HowToAdd
		for _, n := range a.Names {
			u := uses[n.Name]
			l.Names = append(l.Names, assigneeRow{Name: n.Name, Kind: n.Kind, Desc: n.Desc, Items: u.Open, All: u.All})
		}
		shapeRow := map[string]*assigneeRow{}
		for _, s := range a.Shapes {
			l.Shapes = append(l.Shapes, assigneeRow{Shape: s.Shape, Kind: s.Kind, Desc: s.Desc})
		}
		for i := range l.Shapes {
			shapeRow[l.Shapes[i].Shape] = &l.Shapes[i]
		}
		for _, name := range inUse {
			info, u := c.cfg.JudgeAssignee(name), uses[name]
			switch {
			case !info.Allowed:
				l.NotAllowed = append(l.NotAllowed, assigneeRow{Name: name, Kind: info.Kind, Items: u.Open, All: u.All})
			case info.Shape != "":
				r := shapeRow[info.Shape]
				r.Items += u.Open
				r.All += u.All
			}
		}
	} else {
		for _, name := range inUse {
			u := uses[name]
			l.Names = append(l.Names, assigneeRow{Name: name, Kind: config.KindAgent, Items: u.Open, All: u.All})
		}
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, l)
	case "tsv":
		row := func(what string, r assigneeRow) {
			name := r.Name
			if r.Shape != "" {
				name = r.Shape
			}
			writeTSV(c.stdout, what, name, r.Kind, strconv.Itoa(r.Items), strconv.Itoa(r.All), r.Desc)
		}
		for _, r := range l.Names {
			row("name", r)
		}
		for _, r := range l.Shapes {
			row("shape", r)
		}
		row("nobody", l.Nobody)
		for _, r := range l.NotAllowed {
			row("not-allowed", r)
		}
		return nil
	}
	c.printAssignees(l)
	return nil
}

func (c *ctx) printAssignees(l assigneesList) {
	w := c.stdout
	width, kindWidth := columns("NAME"), columns("KIND")
	rows := append(append([]assigneeRow{}, l.Names...), l.Shapes...)
	for _, r := range append(append([]assigneeRow{}, rows...), l.NotAllowed...) {
		width = max(width, columns(r.Name+r.Shape)+2)
		kindWidth = max(kindWidth, columns(r.Kind))
	}
	line := func(name, kind, items, desc string) {
		s := fmt.Sprintf("%s  %s  %5s  %s", pad(name, width), pad(kind, kindWidth), items, desc)
		fmt.Fprintln(w, strings.TrimRight(s, " "))
	}
	line("NAME", "KIND", "ITEMS", "DESC")
	for _, r := range rows {
		line(r.Name+r.Shape, r.Kind, strconv.Itoa(r.Items), r.Desc)
	}
	line("(nobody)", "", strconv.Itoa(l.Nobody.Items), "")
	if !l.Listed {
		fmt.Fprintln(w, "config.toml has no [assignees]: any name may be used, and every assignee counts as an agent")
		return
	}
	if len(l.NotAllowed) > 0 {
		fmt.Fprintln(w, "Not allowed by [assignees] (in use):")
		for _, r := range l.NotAllowed {
			all := ""
			if r.All != r.Items {
				all = fmt.Sprintf("  (%d in all)", r.All)
			}
			line("  "+r.Name, "", strconv.Itoa(r.Items), strings.TrimSpace(all))
		}
		fmt.Fprintln(w, "To give their items an allowed name: atask assignees rename <from> <to>")
	}
	if l.HowToAdd != "" {
		fmt.Fprintln(w, "To add a name: "+l.HowToAdd)
	}
}

func (c *ctx) assigneesRename(from, to string, apply bool) error {
	if err := c.open(); err != nil {
		return err
	}
	bg := context.Background()
	plan, err := item.PlanRename(bg, c.st, c.cfg, from, to)
	if err != nil {
		return err
	}
	if apply {
		if err := item.CheckRenameAssignees(c.cfg, c.actor()); err != nil {
			return err
		}
	}
	if apply && plan.Items > 0 {
		if plan, err = c.items().RenameAssignee(bg, from, to); err != nil {
			return err
		}
	}
	applied := apply && plan.Items > 0
	switch c.format {
	case "json":
		return writeJSON(c.stdout, map[string]any{"applied": applied, "from": from, "to": to,
			"names": plan.Names, "items": plan.Items, "open": plan.Open})
	case "tsv":
		for _, r := range plan.Names {
			writeTSV(c.stdout, r.From, r.To, strconv.Itoa(r.Items), strconv.Itoa(r.Open), strconv.FormatBool(applied))
		}
		return nil
	}
	w := c.stdout
	if plan.Items == 0 {
		if strings.HasSuffix(from, "*") {
			fmt.Fprintf(w, "no item has an assignee that starts with %s: nothing to rename\n", strings.TrimSuffix(from, "*"))
		} else {
			fmt.Fprintf(w, "no item is assigned to %s: nothing to rename\n", from)
		}
		return nil
	}
	if applied {
		fmt.Fprintln(w, "renamed (finished items too; updated_at is kept):")
	} else {
		fmt.Fprintln(w, "would rename (finished items too; updated_at is kept):")
	}
	width := 0
	for _, r := range plan.Names {
		width = max(width, columns(r.From+" → "+r.To))
	}
	for _, r := range plan.Names {
		fmt.Fprintf(w, "  %s  %d (%d unfinished)\n", pad(r.From+" → "+r.To, width), r.Items, r.Open)
	}
	fmt.Fprintf(w, "  %s  %d (%d unfinished)\n", pad("total", width), plan.Items, plan.Open)
	if !applied {
		fmt.Fprintf(w, "nothing was written; to rename: atask assignees rename %s %s --apply\n", shellWord(from), shellWord(to))
	}
	return nil
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellWord quotes s for a shell when it needs it.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
