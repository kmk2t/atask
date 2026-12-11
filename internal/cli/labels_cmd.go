package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
)

const labelsUsage = "labels [add <group> <name> -d <desc> | rm <name> | merge <from> <to> [--apply] | --prune [--apply]]"

type labelRow struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Group    string `json:"group,omitempty"`
	Desc     string `json:"desc"`
	By       string `json:"by,omitempty"`
	Hint     string `json:"hint,omitempty"`
	Open     int    `json:"open"`
	All      int    `json:"all"`
	LastUsed string `json:"last_used"`
	Removed  *int   `json:"removed,omitempty"`
}

func (r labelRow) verdict() string {
	if r.Kind == string(config.LabelGroupKind) {
		return "group:" + r.Group
	}
	return r.Kind
}

func cmdLabels(c *ctx, args []string) error {
	fs := c.flags("labels")
	desc := strFlag(fs, "add: what the label is for (one line; required)", "d", "desc")
	prune := fs.Bool("prune", false, "list the labels config.toml does not allow and the items they would be taken off")
	apply := fs.Bool("apply", false, "with --prune or merge: change the items (in one transaction; updated_at is kept)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	set := given(fs)
	sub := ""
	if len(pos) > 0 {
		sub = pos[0]
	}
	if (set["d"] || set["desc"]) && sub != "add" {
		return usage("labels", "-d goes with labels add")
	}
	if *prune && sub != "" {
		return usage("labels", "--prune takes no other arguments")
	}
	if *apply && !*prune && sub != "merge" {
		return usage("labels", "--apply goes with --prune or labels merge: atask labels --prune --apply")
	}
	switch sub {
	case "":
		if *prune {
			return c.labelsPrune(*apply)
		}
		return c.labelsList()
	case "add":
		if len(pos) != 3 {
			return usage("labels", `expected: atask labels add <group> <name> -d "<what it is for>"`)
		}
		return c.labelsAdd(pos[1], pos[2], *desc)
	case "rm":
		if len(pos) != 2 {
			return usage("labels", "expected: atask labels rm <name>")
		}
		return c.labelsRm(pos[1])
	case "merge":
		if len(pos) != 3 {
			return usage("labels", "expected: atask labels merge <from> <to> [--apply]")
		}
		return c.labelsMerge(pos[1], pos[2], *apply)
	}
	return usage("labels", fmt.Sprintf("unknown labels command %q (add, rm, merge, or --prune)", sub))
}

func (c *ctx) labelRows() ([]labelRow, map[string]config.Registered, error) {
	bg := context.Background()
	list, err := c.st.LabelNames(bg)
	if err != nil {
		return nil, nil, err
	}
	reg := item.Registry(list)
	uses, err := c.st.LabelUses(bg)
	if err != nil {
		return nil, nil, err
	}
	inUse := make([]string, 0, len(uses))
	for name := range uses {
		inUse = append(inUse, name)
	}
	infos := c.cfg.AllLabels(reg, inUse)
	groupRank := map[string]int{}
	for i, g := range c.cfg.Labels.GroupNames() {
		groupRank[g] = i
	}
	rows := make([]labelRow, len(infos))
	rank := make(map[string][2]int, len(infos))
	for i, in := range infos {
		u := uses[in.Name]
		rows[i] = labelRow{Name: in.Name, Kind: string(in.Kind), Group: in.Group, Desc: in.Desc, By: in.By, Hint: in.Hint,
			Open: u.Open, All: u.All, LastUsed: u.LastUsed}
		rank[in.Name] = [2]int{in.Kind.Rank(), groupRank[in.Group]}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rank[rows[i].Name], rank[rows[j].Name]
		switch {
		case a != b:
			return a[0] < b[0] || (a[0] == b[0] && a[1] < b[1])
		case rows[i].All != rows[j].All:
			return rows[i].All > rows[j].All
		}
		return rows[i].Name < rows[j].Name
	})
	return rows, reg, nil
}

func day(t string) string {
	if len(t) >= 10 {
		return t[:10]
	}
	if t == "" {
		return "-"
	}
	return t
}

func labelText(r labelRow) string {
	switch config.LabelKind(r.Kind) {
	case config.LabelDenied:
		return "refused: " + r.Hint
	case config.LabelNotAllowed:
		if r.Hint != "" {
			return "not in [labels]: " + r.Hint
		}
		return "not in [labels]"
	}
	s := r.Desc
	if r.By != "" {
		s += " (by " + r.By + ")"
	}
	return s
}

func columns(s string) int {
	n := 0
	for _, r := range s {
		n++
		if eastAsianWide(r) {
			n++
		}
	}
	return n
}

func eastAsianWide(r rune) bool {
	return (r >= 0x1100 && r <= 0x115f) || (r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) ||
		(r >= 0xac00 && r <= 0xd7a3) || (r >= 0xf900 && r <= 0xfaff) || (r >= 0xfe30 && r <= 0xfe4f) ||
		(r >= 0xff00 && r <= 0xff60) || (r >= 0xffe0 && r <= 0xffe6) || (r >= 0x1f300 && r <= 0x1faff) || (r >= 0x20000 && r <= 0x3fffd)
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-columns(s)))
}

func (c *ctx) printLabelTable(rows []labelRow, withRemoved bool) {
	width, kindWidth := columns("LABEL"), columns("KIND")
	for _, r := range rows {
		width = max(width, columns(r.Name))
		kindWidth = max(kindWidth, columns(r.verdict()))
	}
	line := func(name, kind, open, all, last, text string) {
		s := fmt.Sprintf("%s  %s  %5s  %5s  %-10s  %s", pad(name, width), pad(kind, kindWidth), open, all, last, text)
		fmt.Fprintln(c.stdout, strings.TrimRight(s, " "))
	}
	head := "DESCRIPTION"
	if withRemoved {
		head = "WHY"
	}
	line("LABEL", "KIND", "OPEN", "ALL", "LAST", head)
	for _, r := range rows {
		line(r.Name, r.verdict(), strconv.Itoa(r.Open), strconv.Itoa(r.All), day(r.LastUsed), labelText(r))
	}
}

func (c *ctx) labelsList() error {
	if err := c.open(); err != nil {
		return err
	}
	rows, _, err := c.labelRows()
	if err != nil {
		return err
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, rows)
	case "tsv":
		for _, r := range rows {
			writeTSV(c.stdout, r.Name, r.verdict(), strconv.Itoa(r.Open), strconv.Itoa(r.All), r.LastUsed, r.Desc, r.By, r.Hint)
		}
		return nil
	}
	c.printLabelTable(rows, false)
	if c.cfg.Labels == nil {
		fmt.Fprintln(c.stdout, "config.toml has no [labels]: any label may be used")
	}
	return nil
}

func (c *ctx) labelsAdd(group, name, desc string) error {
	if err := c.open(); err != nil {
		return err
	}
	existed, err := c.items().RegisterLabel(context.Background(), group, name, desc)
	if err != nil {
		return err
	}
	desc = strings.TrimSpace(desc)
	switch c.format {
	case "json":
		return writeJSON(c.stdout, map[string]any{"name": name, "group": group, "desc": desc, "updated": existed})
	case "tsv":
		writeTSV(c.stdout, name, group, desc)
		return nil
	}
	if existed {
		fmt.Fprintf(c.stdout, "label %s (group %s): description changed to: %s\n", name, group, desc)
	} else {
		fmt.Fprintf(c.stdout, "label %s registered in the group %s: %s\n", name, group, desc)
	}
	return nil
}

func (c *ctx) labelsRm(name string) error {
	if err := c.open(); err != nil {
		return err
	}
	if err := c.items().UnregisterLabel(context.Background(), name); err != nil {
		return err
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, map[string]any{"name": name, "removed": true})
	case "tsv":
		writeTSV(c.stdout, name)
		return nil
	}
	fmt.Fprintf(c.stdout, "label %s is no longer registered\n", name)
	return nil
}

func (c *ctx) labelsMerge(from, to string, apply bool) error {
	if err := c.open(); err != nil {
		return err
	}
	bg := context.Background()
	list, err := c.st.LabelNames(bg)
	if err != nil {
		return err
	}
	if err := item.CheckMergeTarget(c.cfg, c.actor(), item.Registry(list), from, to); err != nil {
		return err
	}
	if apply {
		if err := item.CheckTidy(c.cfg, c.actor()); err != nil {
			return err
		}
	}
	plan, err := item.PlanMerge(bg, c.st, from, to)
	if err != nil {
		return err
	}
	if apply && plan.Items > 0 {
		if plan, err = c.items().MergeLabel(bg, from, to); err != nil {
			return err
		}
	}
	applied := apply && plan.Items > 0
	switch c.format {
	case "json":
		out := map[string]any{"applied": applied, "from": from, "to": to, "items": plan.Items, "added": plan.Added}
		return writeJSON(c.stdout, out)
	case "tsv":
		writeTSV(c.stdout, from, to, strconv.Itoa(plan.Items), strconv.Itoa(plan.Added), strconv.FormatBool(applied))
		return nil
	}
	w := c.stdout
	if plan.Items == 0 {
		fmt.Fprintf(w, "no item has the label %s: nothing to merge\n", from)
		return nil
	}
	both := plan.Items - plan.Added
	if !applied {
		fmt.Fprintf(w, "merge %s into %s: %d item(s) have %s (%d of them have %s too); updated_at is kept\n",
			from, to, plan.Items, from, both, to)
		fmt.Fprintf(w, "nothing was written; to merge: atask labels merge %s %s --apply\n", from, to)
		return nil
	}
	fmt.Fprintf(w, "merged %s into %s on %d item(s) (%d of them had %s already); updated_at is kept\n",
		from, to, plan.Items, both, to)
	return nil
}

func (c *ctx) labelsPrune(apply bool) error {
	if err := c.open(); err != nil {
		return err
	}
	if c.cfg.Labels == nil {
		switch c.format {
		case "json":
			return writeJSON(c.stdout, map[string]any{"applied": false, "items": 0, "labels": []labelRow{},
				"reason": "config.toml has no [labels]"})
		case "tsv":
			return nil
		}
		fmt.Fprintln(c.stdout, "nothing to take off: config.toml has no [labels], so any label may be used")
		return nil
	}
	if apply {
		if err := item.CheckTidy(c.cfg, c.actor()); err != nil {
			return err
		}
	}
	bg := context.Background()
	plan, err := item.PlanPrune(bg, c.st, c.cfg)
	if err != nil {
		return err
	}
	rows, _, err := c.labelRows()
	if err != nil {
		return err
	}
	if apply && plan.Items > 0 {
		if plan, err = c.items().PruneLabels(bg); err != nil {
			return err
		}
	}
	applied := apply && plan.Items > 0
	var gone []labelRow
	total := 0
	for _, r := range rows {
		if n, ok := plan.Removed[r.Name]; ok {
			r.Removed = &n
			total += n
			gone = append(gone, r)
		}
	}
	switch c.format {
	case "json":
		out := map[string]any{"applied": applied, "items": plan.Items, "labels": orEmptyRows(gone)}
		return writeJSON(c.stdout, out)
	case "tsv":
		for _, r := range gone {
			writeTSV(c.stdout, r.Name, r.verdict(), strconv.Itoa(*r.Removed), strconv.Itoa(r.Open), r.LastUsed, r.Hint)
		}
		return nil
	}
	w := c.stdout
	if plan.Items == 0 {
		fmt.Fprintln(w, "nothing to take off: every label on the items is allowed by config.toml")
		return nil
	}
	if applied {
		fmt.Fprintln(w, "labels taken off (not allowed by config.toml):")
	} else {
		fmt.Fprintln(w, "labels to take off (not allowed by config.toml):")
	}
	c.printLabelTable(gone, true)
	if applied {
		fmt.Fprintf(w, "took %d label(s) off %d item(s); updated_at is kept\n", total, plan.Items)
		return nil
	}
	fmt.Fprintf(w, "would take %d label(s) off %d item(s); updated_at is kept\n", total, plan.Items)
	fmt.Fprintln(w, "nothing was written; to take them off: atask labels --prune --apply")
	return nil
}

func orEmptyRows(rows []labelRow) []labelRow {
	if rows == nil {
		return []labelRow{}
	}
	return rows
}
