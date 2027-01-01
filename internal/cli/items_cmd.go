package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

const (
	useBody     = "description"
	useBodyFile = "read the description from a file (- for stdin)"
	useStatus   = "status: open, waiting, review, done, cancelled or one added in [status] of config.toml (atask statuses)"
	useAssignee = "assignee: whose turn it is"
	usePriority = "priority: 1 or more, the smaller the higher (0: none)"
	useLabel    = "labels, as a,b or by repeating the flag"
	useThread   = "thread name"
	useDue      = "due date, yyyy-MM-dd: the day to have it done by, or to look at it again"
	useLink     = "link, as '<url>' or '<url> <name>' (http or https); repeat the flag for more"
	useNote     = "note, kept as a comment"
)

func cmdAdd(c *ctx, args []string) error {
	fs := c.flags("add")
	body := strFlag(fs, useBody, "b", "body")
	bodyFile := fs.String("body-file", "", useBodyFile)
	status := strFlag(fs, useStatus, "s", "status")
	assignee := strFlag(fs, useAssignee, "a", "assignee")
	var priority int
	fs.IntVar(&priority, "p", 0, usePriority)
	fs.IntVar(&priority, "priority", 0, usePriority)
	labelArgs := listVar(fs, useLabel, "l", "label")
	thread := fs.String("thread", "", useThread)
	due := fs.String("due", "", useDue)
	linkArgs := listVar(fs, useLink, "link")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usage("add", `expected: atask add "<title>"`)
	}
	labels, err := item.ParseLabels(*labelArgs)
	if err != nil {
		return err
	}
	links, err := parseLinks(*linkArgs)
	if err != nil {
		return err
	}
	text, err := c.bodyOf("add", body, bodyFile)
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	id, err := c.items().Add(context.Background(), item.AddInput{
		Title: pos[0], Body: text, Status: *status, Assignee: *assignee, Priority: priority, Labels: labels, Thread: *thread,
		Due: *due, Links: links,
	})
	if err != nil {
		return err
	}
	return c.printID(id)
}

func parseLinks(args []string) ([]store.Link, error) {
	var out []store.Link
	for _, a := range args {
		l, err := item.ParseLink(a)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func cmdPost(c *ctx, args []string) error {
	fs := c.flags("post")
	body := strFlag(fs, useBody, "b", "body")
	bodyFile := fs.String("body-file", "", useBodyFile)
	threadFlag := fs.String("thread", "", useThread)
	replyTo := fs.String("reply-to", "", "number of the item this continues (added to the description as → atask-n)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return usage("post", `expected: atask post <name> "<title>"`)
	}
	text, err := c.bodyOf("post", body, bodyFile)
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	ctx := context.Background()
	if *replyTo != "" {
		ref, err := parseID(*replyTo)
		if err != nil {
			return err
		}
		if _, err := c.st.Item(ctx, ref); errors.Is(err, store.ErrNotFound) {
			return item.NotFound(ref)
		} else if err != nil {
			return err
		}
		if text != "" {
			text += "\n"
		}
		text += "→ " + item.Ref(ref)
	}
	// An unknown name is reported before a missing thread.
	if _, ok := c.cfg.Preset(pos[0]); !ok {
		_, err := c.items().Post(ctx, pos[0], item.AddInput{})
		return err
	}
	thread, err := c.thread(*threadFlag)
	if err != nil {
		return err
	}
	id, err := c.items().Post(ctx, pos[0], item.AddInput{Title: pos[1], Body: text, Thread: thread})
	if err != nil {
		return err
	}
	return c.printID(id)
}

func cmdLs(c *ctx, args []string) error {
	fs := c.flags("ls")
	status := strFlag(fs, "only these statuses (a,b); any name, also one config.toml no longer lists", "s", "status")
	assignee := strFlag(fs, "only items of this assignee", "a", "assignee")
	who := fs.String("who", "", `only items assigned to a person ([assignees] kind = "person"), to anyone else (agents), or to nobody`)
	labelArgs := listVar(fs, "only items with every one of these labels", "l", "label")
	threadFlag := fs.String("thread", "", "only this thread, in order")
	mine := fs.Bool("mine", false, "only the current thread, in order")
	all := fs.Bool("all", false, "finished items too")
	closed := fs.Bool("closed", false, "only finished items")
	since := fs.String("since", "", "only items updated at or after this time (yyyy-MM-dd or ISO 8601)")
	grep := fs.String("grep", "", "only items with this text in the title, description, report or links")
	dueBy := fs.String("due-by", "", "only items due on or before this day (yyyy-MM-dd or today)")
	sortBy := fs.String("sort", "", "due: the earliest due date first, items without one last")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	set := given(fs)
	if *dueBy == "today" {
		*dueBy = c.app.Now().Format(time.DateOnly)
	}
	switch {
	case len(pos) != 0:
		return usage("ls", "ls takes no positional arguments")
	case *all && *closed:
		return usage("ls", "use either --all or --closed")
	case *mine && *threadFlag != "":
		return usage("ls", "use either --thread or --mine")
	case *since != "" && !item.ValidSince(*since):
		return usage("ls", "--since takes yyyy-MM-dd or an ISO 8601 time like 2006-01-02T15:04:05+09:00")
	case set["due-by"] && !item.ValidDay(*dueBy):
		return usage("ls", "--due-by takes yyyy-MM-dd or today")
	case set["sort"] && *sortBy != "due":
		return usage("ls", "--sort takes due")
	case set["who"] && !slices.Contains(config.WhoValues, *who):
		return usage("ls", "--who takes "+strings.Join(config.WhoValues, ", "))
	case set["who"] && (set["a"] || set["assignee"]):
		return usage("ls", "use either -a or --who")
	}
	f := store.Filter{Since: *since, Grep: *grep, DueBy: *dueBy, ByDue: set["sort"]}
	switch {
	case set["s"] || set["status"]:
		for _, s := range strings.Split(*status, ",") {
			if s = strings.TrimSpace(s); s != "" {
				f.Statuses = append(f.Statuses, s)
			}
		}
		if len(f.Statuses) == 0 {
			return usage("ls", "-s takes one or more statuses, like -s waiting,review")
		}
	case *closed:
		f.Statuses = []string{config.StatusDone, config.StatusCancelled}
	case !*all:
		f.Statuses = []string{config.StatusOpen, config.StatusWaiting, config.StatusReview}
	}
	if set["a"] || set["assignee"] {
		f.Assignee = assignee
	}
	if f.Labels, err = item.ParseLabels(*labelArgs); err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	if set["s"] || set["status"] {
		for _, s := range f.Statuses {
			known, err := item.CheckStatusName(c.cfg, s)
			if err != nil {
				return err
			}
			if !known {
				fmt.Fprintf(c.stderr, "atask: warning: status %q is not in config.toml (see: atask statuses)\n", s)
			}
		}
	}
	if *mine || *threadFlag != "" {
		thread, err := c.thread(*threadFlag)
		if err != nil {
			return err
		}
		f.Thread, f.ByID = &thread, true
	}
	list, err := c.st.List(context.Background(), f)
	if err != nil {
		return err
	}
	if set["who"] {
		list = slices.DeleteFunc(list, func(it store.Item) bool { return c.cfg.Who(it.Assignee) != *who })
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, list)
	case "tsv":
		for _, it := range list {
			writeTSV(c.stdout, slices.Concat(itemRow(it), extraRow(it))...)
		}
	default:
		for _, it := range list {
			fmt.Fprintln(c.stdout, itemLine(it, f.Thread == nil))
		}
	}
	return nil
}

func cmdShow(c *ctx, args []string) error {
	fs := c.flags("show")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usage("show", "expected: atask show <n>")
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	ctx := context.Background()
	it, err := c.st.Item(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return item.NotFound(id)
	}
	if err != nil {
		return err
	}
	comments, err := c.st.Comments(ctx, id)
	if err != nil {
		return err
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, struct {
			store.Item
			Comments []store.Comment `json:"comments"`
		}{it, comments})
	case "tsv":
		writeTSV(c.stdout, slices.Concat(itemRow(it), []string{it.Body, it.Report}, extraRow(it))...)
		return nil
	}
	w := c.stdout
	fmt.Fprintf(w, "%s [%s] %s\n", item.Ref(it.ID), it.Status, it.Title)
	field := func(name, value string) {
		if value != "" {
			fmt.Fprintf(w, "%-10s%s\n", name+":", value)
		}
	}
	field("assignee", it.Assignee)
	if it.Priority > 0 {
		field("priority", fmt.Sprint(it.Priority))
	}
	field("labels", strings.Join(it.Labels, ", "))
	field("thread", it.Thread)
	field("due", it.Due)
	for _, l := range it.Links {
		field("link", l.String())
	}
	field("created", it.CreatedAt)
	field("updated", it.UpdatedAt)
	field("closed", deref(it.ClosedAt))
	if it.Body != "" {
		fmt.Fprintf(w, "\n%s\n", it.Body)
	}
	if it.Report != "" {
		fmt.Fprintf(w, "\n-- report\n%s\n", it.Report)
	}
	for _, cm := range comments {
		fmt.Fprintf(w, "\n-- %s, %s\n%s\n", cm.Author, cm.CreatedAt, cm.Body)
	}
	return nil
}

func cmdEdit(c *ctx, args []string) error {
	fs := c.flags("edit")
	title := fs.String("title", "", "new title")
	body := strFlag(fs, useBody, "b", "body")
	bodyFile := fs.String("body-file", "", useBodyFile)
	status := strFlag(fs, useStatus, "s", "status")
	assignee := strFlag(fs, useAssignee+` ("" clears it)`, "a", "assignee")
	var priority int
	fs.IntVar(&priority, "p", 0, usePriority)
	fs.IntVar(&priority, "priority", 0, usePriority)
	labelArgs := listVar(fs, "labels to add, as a,b or by repeating the flag", "l", "label")
	unlabelArgs := listVar(fs, "labels to remove", "unlabel")
	thread := fs.String("thread", "", useThread+` ("" clears it)`)
	due := fs.String("due", "", useDue+` ("" clears it)`)
	linkArgs := listVar(fs, useLink+"; one that is there gets the new name", "link")
	unlinkArgs := listVar(fs, "URL of a link to remove; repeat the flag for more", "unlink")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usage("edit", "expected: atask edit <n> [flags] (one item at a time)")
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	set := given(fs)
	var in item.EditInput
	if set["title"] {
		in.Title = title
	}
	if set["b"] || set["body"] || set["body-file"] {
		if (set["b"] || set["body"]) && set["body-file"] {
			return usage("edit", "use either -b or --body-file, not both")
		}
		text := *body
		if set["body-file"] {
			if text, err = c.readBody(*bodyFile); err != nil {
				return err
			}
		}
		in.Body = &text
	}
	if set["s"] || set["status"] {
		in.Status = status
	}
	if set["a"] || set["assignee"] {
		in.Assignee = assignee
	}
	if set["p"] || set["priority"] {
		in.Priority = &priority
	}
	if set["thread"] {
		in.Thread = thread
	}
	if in.AddLabels, err = item.ParseLabels(*labelArgs); err != nil {
		return err
	}
	// Labels to remove are not checked: a label that cannot exist is simply not there.
	for _, u := range *unlabelArgs {
		for _, l := range strings.Split(u, ",") {
			if l = strings.TrimSpace(l); l != "" {
				in.RemoveLabels = append(in.RemoveLabels, l)
			}
		}
	}
	if set["due"] {
		in.Due = due
	}
	if in.AddLinks, err = parseLinks(*linkArgs); err != nil {
		return err
	}
	in.RemoveLinks = *unlinkArgs
	if in.Empty() {
		return usage("edit", "nothing to change: give at least one of --title, -b, -s, -a, -p, -l, --unlabel, --thread, --due, --link, --unlink")
	}
	if err := c.open(); err != nil {
		return err
	}
	if _, err := c.items().Edit(context.Background(), id, in); err != nil {
		return err
	}
	return c.printID(id)
}

// closer is done and its 0.x names resolve and close, which also read
// --if open as "only when it is not finished yet".
func closer(name string) func(*ctx, []string) error {
	return func(c *ctx, args []string) error {
		fs := c.flags(name)
		note := strFlag(fs, useNote, "m", "note")
		ifStatus := new(string)
		if name != "done" {
			fs.StringVar(ifStatus, "if", "", "fail (exit 3) when the item is already finished; only \"open\" is accepted")
		}
		var ids []int64
		var err error
		if name == "done" {
			ids, err = c.distinctIDs(fs, args)
		} else {
			var id int64
			id, err = c.oneID(fs, args)
			ids = []int64{id}
		}
		if err != nil {
			return err
		}
		if *ifStatus != "" && *ifStatus != config.StatusOpen {
			return usage(name, "--if takes only open (atask "+name+" is atask done now)")
		}
		if err := c.open(); err != nil {
			return err
		}
		return c.closeEach(ids, func(id int64) error {
			_, err := c.items().Done(context.Background(), id, item.CloseInput{Note: *note, IfActive: *ifStatus != ""})
			return err
		})
	}
}

func cmdCancel(c *ctx, args []string) error {
	fs := c.flags("cancel")
	note := strFlag(fs, "why (required), kept as a comment", "m", "note")
	ids, err := c.distinctIDs(fs, args)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*note) == "" {
		return errs.New(errs.Usage, fmt.Sprintf(`say why: atask cancel %s -m "<reason>"`, item.Ref(ids[0])), "cancel needs a reason")
	}
	if err := c.open(); err != nil {
		return err
	}
	return c.closeEach(ids, func(id int64) error {
		_, err := c.items().Cancel(context.Background(), id, *note)
		return err
	})
}

func cmdReopen(c *ctx, args []string) error {
	id, err := c.oneID(c.flags("reopen"), args)
	if err != nil {
		return err
	}
	if err := c.open(); err != nil {
		return err
	}
	if _, err := c.items().Reopen(context.Background(), id); err != nil {
		return err
	}
	return c.printID(id)
}

func (c *ctx) closeEach(ids []int64, closeItem func(int64) error) error {
	var failed []string
	var code errs.Code
	for _, id := range ids {
		err := closeItem(id)
		if err == nil {
			if err := c.printID(id); err != nil {
				return err
			}
			continue
		}
		if len(ids) == 1 || (c.shadow != nil && errors.Is(err, c.shadow)) {
			return err
		}
		c.printError(fmt.Errorf("%s: %w", item.Ref(id), err))
		if len(failed) == 0 {
			code = errs.CodeOf(err)
		}
		failed = append(failed, item.Ref(id))
	}
	if len(failed) == 0 {
		return nil
	}
	return errs.New(code, "", "not closed: %s (%d of %d)", strings.Join(failed, ", "), len(failed), len(ids))
}

func (c *ctx) distinctIDs(fs *flag.FlagSet, args []string) ([]int64, error) {
	name := fs.Name()
	pos, err := c.parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) == 0 {
		return nil, usage(name, "expected: atask "+name+" <n>...")
	}
	var ids []int64
	for _, p := range pos {
		id, err := parseID(p)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// oneID parses a command that takes exactly one item number.
func (c *ctx) oneID(fs *flag.FlagSet, args []string) (int64, error) {
	name := fs.Name()
	pos, err := c.parse(fs, args)
	if err != nil {
		return 0, err
	}
	if len(pos) != 1 {
		return 0, usage(name, "expected: atask "+name+" <n> (one item at a time)")
	}
	return parseID(pos[0])
}

func cmdComment(c *ctx, args []string) error {
	fs := c.flags("comment")
	bodyFile := fs.String("body-file", "", "read the comment from a file (- for stdin)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if !(len(pos) == 2 && *bodyFile == "") && !(len(pos) == 1 && *bodyFile != "") {
		return usage("comment", `expected: atask comment <n> "<text>" or atask comment <n> --body-file <path|->`)
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	var text string
	if *bodyFile != "" {
		if text, err = c.readBody(*bodyFile); err != nil {
			return err
		}
	} else {
		text = pos[1]
	}
	if err := c.open(); err != nil {
		return err
	}
	if _, err := c.items().Comment(context.Background(), id, text); err != nil {
		return err
	}
	return c.printID(id)
}

// report <n> shows the report; with text it adds to the end, with --replace
// it puts the text in its place.
func cmdReport(c *ctx, args []string) error {
	fs := c.flags("report")
	bodyFile := fs.String("body-file", "", "read the text from a file (- for stdin)")
	replace := fs.Bool("replace", false, "put the text in place of the report (empty text clears it)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	show := len(pos) == 1 && *bodyFile == "" && !*replace
	if !show && !(len(pos) == 2 && *bodyFile == "") && !(len(pos) == 1 && *bodyFile != "") {
		return usage("report", `expected: atask report <n>, atask report <n> "<text>" or atask report <n> --body-file <path|-> (--replace: in place of the report)`)
	}
	id, err := parseID(pos[0])
	if err != nil {
		return err
	}
	if show {
		return c.showReport(id)
	}
	var text string
	if *bodyFile != "" {
		if text, err = c.readBody(*bodyFile); err != nil {
			return err
		}
	} else {
		text = pos[1]
	}
	if err := c.open(); err != nil {
		return err
	}
	if err := c.items().Report(context.Background(), id, text, *replace); err != nil {
		return err
	}
	return c.printID(id)
}

func (c *ctx) showReport(id int64) error {
	if err := c.open(); err != nil {
		return err
	}
	it, err := c.st.Item(context.Background(), id)
	if errors.Is(err, store.ErrNotFound) {
		return item.NotFound(id)
	}
	if err != nil {
		return err
	}
	switch c.format {
	case "json":
		return writeJSON(c.stdout, struct {
			ID     int64  `json:"id"`
			Title  string `json:"title"`
			Report string `json:"report"`
		}{it.ID, it.Title, it.Report})
	case "tsv":
		writeTSV(c.stdout, strconv.FormatInt(it.ID, 10), it.Report)
		return nil
	}
	if it.Report != "" {
		fmt.Fprintln(c.stdout, it.Report)
	}
	return nil
}

func cmdKeepOpen(c *ctx, args []string) error {
	fs := c.flags("keep-open")
	off := fs.Bool("off", false, "take it back")
	threadFlag := fs.String("thread", "", useThread)
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if !(*off && len(pos) == 0) && !(!*off && len(pos) == 1 && strings.TrimSpace(pos[0]) != "") {
		return usage("keep-open", `expected: atask keep-open "<reason>" or atask keep-open --off`)
	}
	if err := c.open(); err != nil {
		return err
	}
	thread, err := c.thread(*threadFlag)
	if err != nil {
		return err
	}
	ctx := context.Background()
	var ids []int64
	var reason *string
	if *off {
		if ids, err = c.items().KeepOff(ctx, thread); err != nil {
			return err
		}
	} else {
		id, err := c.items().KeepOpen(ctx, thread, pos[0])
		if err != nil {
			return err
		}
		ids, reason = []int64{id}, &pos[0]
	}
	if c.format == "json" {
		if ids == nil {
			ids = []int64{}
		}
		return writeJSON(c.stdout, map[string]any{"thread": thread, "keep_open": reason, "ids": ids})
	}
	for _, id := range ids {
		fmt.Fprintln(c.stdout, id)
	}
	return nil
}
