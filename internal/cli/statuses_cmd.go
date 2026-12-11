package cli

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/kmk2t/atask/internal/config"
)

type statusRow struct {
	Name  string      `json:"name"`
	Kind  config.Kind `json:"kind"`
	Desc  string      `json:"desc"`
	Items int         `json:"items"`
}

func cmdStatuses(c *ctx, args []string) error {
	fs := c.flags("statuses")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usage("statuses", "statuses takes no positional arguments")
	}
	if err := c.open(); err != nil {
		return err
	}
	counts, err := c.st.StatusCounts(context.Background())
	if err != nil {
		return err
	}
	rows := statusRows(c.cfg, counts)
	switch c.format {
	case "json":
		return writeJSON(c.stdout, rows)
	case "tsv":
		for _, r := range rows {
			writeTSV(c.stdout, r.Name, string(r.Kind), strconv.Itoa(r.Items), r.Desc)
		}
		return nil
	}
	width := len("STATUS")
	for _, r := range rows {
		width = max(width, len([]rune(r.Name)))
	}
	line := func(name, kind, items, desc string) {
		s := fmt.Sprintf("%-"+strconv.Itoa(width)+"s  %-13s  %5s  %s", name, kind, items, desc)
		fmt.Fprintln(c.stdout, strings.TrimRight(s, " "))
	}
	line("STATUS", "KIND", "ITEMS", "DESCRIPTION")
	for _, r := range rows {
		line(r.Name, string(r.Kind), strconv.Itoa(r.Items), r.Desc)
	}
	return nil
}

func statusRows(cfg config.Config, counts map[string]int) []statusRow {
	rows := []statusRow{}
	for _, s := range cfg.Statuses {
		rows = append(rows, statusRow{Name: s.Name, Kind: s.Kind, Desc: s.Desc, Items: counts[s.Name]})
	}
	var other []string
	for name := range counts {
		if !cfg.HasStatus(name) {
			other = append(other, name)
		}
	}
	sort.Strings(other)
	for _, name := range other {
		rows = append(rows, statusRow{Name: name, Kind: config.KindNotInConfig, Items: counts[name]})
	}
	return rows
}
