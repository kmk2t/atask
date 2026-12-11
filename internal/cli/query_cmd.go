package cli

import (
	"context"
	"fmt"
	"strconv"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/item"
)

// Queries for session managers that poll every few seconds. They never
// write, and a thread without items is not an error: it is reported as
// "nothing" so a polling loop needs no special case. The names and the
// output are those of 0.x (the json keys too); what changed is the
// condition, which is now the item's status.

func (c *ctx) threadArg(cmd string, args []string) (string, error) {
	fs := c.flags(cmd)
	pos, err := c.parse(fs, args)
	if err != nil {
		return "", err
	}
	if len(pos) != 1 {
		return "", usage(cmd, "expected: atask "+cmd+" <thread>")
	}
	if err := c.open(); err != nil {
		return "", err
	}
	return pos[0], nil
}

// awaiting <thread>: the thread's newest item (keep-open items aside) when it
// is waiting or in review; otherwise nothing. The name is the item's preset
// label, or its status when it has none.
// text: name    tsv: name number
func cmdAwaiting(c *ctx, args []string) error {
	thread, err := c.threadArg("awaiting", args)
	if err != nil {
		return err
	}
	it, name, waiting, err := item.Awaiting(context.Background(), c.st, c.cfg, thread)
	if err != nil {
		return err
	}
	if c.format == "json" {
		out := map[string]any{"thread": thread, "kind": nil, "id": nil}
		if waiting {
			out["kind"], out["id"] = name, it.ID
		}
		return writeJSON(c.stdout, out)
	}
	if !waiting {
		return nil
	}
	if c.format == "tsv" {
		writeTSV(c.stdout, name, strconv.FormatInt(it.ID, 10))
		return nil
	}
	fmt.Fprintln(c.stdout, name)
	return nil
}

// counts: every thread with the number of its items that carry the label of
// a preset that waits (status waiting or review), whatever their status now.
// Items are only added, so a number that grew means something new was posted.
// tsv: thread count
func cmdCounts(c *ctx, args []string) error {
	fs := c.flags("counts")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usage("counts", "expected: atask counts")
	}
	if err := c.open(); err != nil {
		return err
	}
	list, err := c.st.LabelCounts(context.Background(), c.cfg.AwaitingNames())
	if err != nil {
		return err
	}
	if c.format == "json" {
		return writeJSON(c.stdout, list)
	}
	for _, tc := range list {
		writeTSV(c.stdout, tc.Thread, strconv.Itoa(tc.Count))
	}
	return nil
}

// open-count <thread>: the number of waiting and review items, or "-" when
// the thread has no items at all. Open items are not counted.
func cmdOpenCount(c *ctx, args []string) error {
	thread, err := c.threadArg("open-count", args)
	if err != nil {
		return err
	}
	n, exists, err := c.st.StatusCount(context.Background(), thread, config.StatusWaiting, config.StatusReview)
	if err != nil {
		return err
	}
	if c.format == "json" {
		out := map[string]any{"thread": thread, "open": nil}
		if exists {
			out["open"] = n
		}
		return writeJSON(c.stdout, out)
	}
	if !exists {
		fmt.Fprintln(c.stdout, "-")
		return nil
	}
	fmt.Fprintln(c.stdout, n)
	return nil
}

// keep <thread>: why the thread's session should stay open, or nothing.
func cmdKeep(c *ctx, args []string) error {
	thread, err := c.threadArg("keep", args)
	if err != nil {
		return err
	}
	text, ok, err := item.KeepReason(context.Background(), c.st, thread)
	if err != nil {
		return err
	}
	var reason *string
	if ok {
		reason = &text
	}
	if c.format == "json" {
		return writeJSON(c.stdout, map[string]any{"thread": thread, "keep_open": reason})
	}
	if ok {
		writeTSV(c.stdout, text)
	}
	return nil
}
