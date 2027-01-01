// Package cli implements the atask command line: subcommands, output
// formats and exit codes. Run is the whole program; main only calls it.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

// Version is set at build time with -ldflags "-X github.com/kmk2t/atask/internal/cli.Version=…".
// Left as "dev", atask reads the module version from the build info (buildVersion).
var Version = "dev"

// Run runs atask with the given arguments (without the program name) and
// environment, and returns the exit code. It reads nothing else from the
// process environment except the working directory.
func Run(args []string, env map[string]string, stdin io.Reader, stdout, stderr io.Writer) int {
	app := App{Now: time.Now, Getwd: os.Getwd}
	return app.Run(args, env, stdin, stdout, stderr)
}

// App holds what Run depends on, so tests can fix the clock and the cwd, stop
// atask web (Ctx), keep it from starting a browser (OpenBrowser) and give it
// the addresses --lan chooses from (LANAddrs).
type App struct {
	Now         func() time.Time
	Getwd       func() (string, error)
	Ctx         context.Context
	OpenBrowser func(url string) error
	LANAddrs    func() ([]net.IP, error)
}

// EnvMap turns os.Environ-style "K=V" pairs into a map.
func EnvMap(pairs []string) map[string]string {
	m := make(map[string]string, len(pairs))
	for _, p := range pairs {
		if k, v, ok := strings.Cut(p, "="); ok {
			m[k] = v
		}
	}
	return m
}

type command struct {
	name    string
	usage   string
	summary string
	run     func(*ctx, []string) error
	hidden  bool // not listed in help (aliases kept for one version)
}

// helpGroups are the headings of `atask help`, by the command each one is
// printed above (commands is in help order): the six everyday commands (with
// cancel and reopen next to done), what a working session writes, the rest.
var helpGroups = map[string]string{
	"add":  "Everyday:",
	"post": "Talking between sessions:",
	"web":  "Other:",
}

var commands []command

func init() {
	commands = []command{
		{name: "add", usage: "add <title> [-b <text>|--body-file <path|->] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]']",
			summary: "add an item; prints its number", run: cmdAdd},
		{name: "ls", usage: "ls [-s <status,…>] [-a <who>|--who people|agents|nobody] [-l a,b] [--thread <name>|--mine] [--all|--closed] [--since <day>] [--grep <text>] [--due-by <day>] [--sort due]",
			summary: `list unfinished items: by priority, then the most recently updated (one thread: by number); --who: only items assigned to a person ([assignees] kind = "person"), to anyone else, or to nobody; --due-by: only items due on or before the day (or today)`, run: cmdLs},
		{name: "board", usage: boardUsage,
			summary: "the unfinished items by whose turn they are: waiting for people (a person's items), waiting for an answer or a check " +
				"(waiting or review with an agent or nobody), in progress (open with an agent); open items nobody has and parked ones are counted " +
				"(--all lists the open items nobody has)", run: cmdBoard},
		{name: "show", usage: "show <n>", summary: "show one item with its description and comments", run: cmdShow},
		{name: "edit", usage: "edit <n> [--title …] [-b …|--body-file …] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--unlabel a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]'] [--unlink <url>]",
			summary: `change one item (-l adds labels, -a "" clears the assignee, -p 0 removes the priority, --due "" the due date; --link adds a link, --unlink removes one)`, run: cmdEdit},
		{name: "done", usage: "done <n>... [-m <note>]", summary: "finish items; the note is kept as a comment on each (already done: nothing is written; cancelled: becomes done); of several, one that fails does not stop the others", run: closer("done")},
		{name: "cancel", usage: "cancel <n>... -m <reason>", summary: "close items as not done (already cancelled: nothing is written; done: becomes cancelled); of several, one that fails does not stop the others", run: cmdCancel},
		{name: "reopen", usage: "reopen <n>", summary: "make a done or cancelled item open again", run: cmdReopen},
		{name: "comment", usage: "comment <n> <text>|--body-file <path|->", summary: "add a comment to an item", run: cmdComment},
		{name: "report", usage: "report <n> [<text>|--body-file <path|->] [--replace]",
			summary: "show an item's report (what was done, in words that can go outside), add text to its end, or --replace it", run: cmdReport},
		{name: "post", usage: "post <name> <title> [-b <text>|--body-file <path|->] [--thread <name>] [--reply-to <n>]",
			summary: "add an item to the current thread from a [post] preset (start, question, done …); prints its number", run: cmdPost},
		{name: "keep-open", usage: "keep-open <reason>|--off [--thread <name>]", summary: "say (or take back) that the thread's session should stay open", run: cmdKeepOpen},
		{name: "web", usage: "web [--port <n>] [--no-open] [--interval <duration>] [--lan] [--lan-ip <address>]",
			summary: "serve the items to a browser on this machine (127.0.0.1), with done, comment, status, priority and labels (--lan: for phones on the same network too)", run: cmdWeb},
		{name: "init", usage: "init [dir]", summary: "create .atask/ (database and config.toml) in dir (default: cwd)", run: cmdInit},
		{name: "config", usage: "config show", summary: "show the workspace in use and the effective config", run: cmdConfig},
		{name: "statuses", usage: "statuses", summary: "list the statuses: kind (built-in, parked, not in config), description and number of items", run: cmdStatuses},
		{name: "labels", usage: labelsUsage,
			summary: "list the labels with what they are for, who puts them on and how many items have them; add / rm register a name in a group of [labels]; " +
				"merge moves items to another label; --prune takes off the labels config.toml does not allow (merge and --prune write only with --apply)", run: cmdLabels},
		{name: "assignees", usage: assigneesUsage,
			summary: "list the assignee names and shapes in [assignees] with their kind (person or agent), what each is for and how many unfinished items each has, " +
				"then the names in use that [assignees] does not allow; rename gives every item assigned to <from> the assignee <to> " +
				"(a trailing * on both renames by prefix: 'session:*' 'worker:*'; writes only with --apply; updated_at is kept)", run: cmdAssignees},
		{name: "backup", usage: "backup", summary: "copy the database to <workspace>/backups/ (VACUUM INTO); prints the file", run: cmdBackup},
		{name: "migrate", usage: "migrate [--apply]",
			summary: "show what moving an older database (schema version 1 to 7) to the current format would do; --apply moves it", run: cmdMigrate},
		{name: "awaiting", usage: "awaiting <thread>", summary: "for scripts: the name of the thread's newest item when it is waiting or in review (else nothing); --format tsv adds the number (name<TAB>number)", run: cmdAwaiting},
		{name: "counts", usage: "counts", summary: "for scripts: thread<TAB>number of items posted as waiting or review, for every thread", run: cmdCounts},
		{name: "open-count", usage: "open-count <thread>", summary: "for scripts: the number of waiting and review items (- if the thread has no items)", run: cmdOpenCount},
		{name: "keep", usage: "keep <thread>", summary: "for scripts: the thread's keep-open reason (else nothing)", run: cmdKeep},
		{name: "version", usage: "version", summary: "print the version", run: cmdVersion},
		{name: "help", usage: "help", summary: "show this help", run: cmdHelp},

		// 0.x names, kept for one version so running sessions and scripts go on working.
		{name: "resolve", usage: "resolve <n> [--note <text>] [--if open]", summary: "0.x name of done", run: closer("resolve"), hidden: true},
		{name: "close", usage: "close <n> [--note <text>] [--if open]", summary: "0.x name of done", run: closer("close"), hidden: true},
	}
}

// gone are commands that exist in other versions: what to say instead of
// "unknown command".
var gone = map[string][2]string{
	"todo":    {"atask todo is gone: todos are items now", "use atask ls / add / edit / done (atask todo set → atask edit)"},
	"threads": {"atask threads is gone", "use atask ls -s waiting,review, or atask ls --thread <name> --all"},
	"ticket":  {"atask ticket is gone: tickets are items with a label now", "use atask add <title> -l <series> and atask ls -l <series>"},
	"export":  {"atask export is gone", "atask backup copies the database"},
	"history": {"atask history is gone", "atask backup copies the database"},
	"import":  {"atask import is gone", "add items with atask add"},
}

// ctx is one invocation.
type ctx struct {
	app    *App
	env    map[string]string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	cwd    string
	home   string

	// global flags (may also be given after the subcommand)
	db     string
	format string

	ws  config.Workspace
	cfg config.Config
	st  *store.Store

	// shadow is set when ATASK_DB chose another database than the .atask/
	// found from the cwd (config.Shadowed): writes return it, reads warn.
	shadow     error
	shadowWarn string
}

// Run is Run with this App's clock and cwd.
func (a *App) Run(args []string, env map[string]string, stdin io.Reader, stdout, stderr io.Writer) int {
	c := &ctx{app: a, env: env, stdin: stdin, stdout: stdout, stderr: stderr, home: env["HOME"], format: "text"}
	err := c.run(args)
	if c.st != nil {
		c.st.Close()
	}
	if c.shadow != nil && !errors.Is(err, c.shadow) {
		fmt.Fprintf(stderr, "atask: warning: %s\n", c.shadowWarn)
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	c.printError(err)
	return int(errs.CodeOf(err))
}

func (c *ctx) printError(err error) {
	fmt.Fprintf(c.stderr, "atask: %s\n", err)
	if h := errs.HintOf(err); h != "" {
		fmt.Fprintf(c.stderr, "  hint: %s\n", strings.ReplaceAll(h, "\n", "\n        "))
	}
}

func (c *ctx) run(args []string) error {
	wd, err := c.app.Getwd()
	if err != nil {
		return err
	}
	c.cwd = wd

	global := c.flags("atask")
	if err := global.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			c.printHelp(c.stdout)
		}
		return err
	}
	rest := global.Args()
	if len(rest) == 0 {
		c.printHelp(c.stdout)
		return nil
	}
	name, args := rest[0], rest[1:]
	for _, cmd := range commands {
		if cmd.name == name {
			return cmd.run(c, args)
		}
	}
	if g, ok := gone[name]; ok {
		return errs.New(errs.Usage, g[1], "%s", g[0])
	}
	return errs.New(errs.Usage, "run `atask help` to see the commands", "unknown command %q", name)
}

// flags returns a FlagSet with the global flags registered.
func (c *ctx) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&c.db, "db", c.db, "database file or workspace directory")
	fs.StringVar(&c.format, "format", c.format, "output format: text, tsv or json")
	return fs
}

// parse parses flags that may appear before, between or after positional
// arguments, and returns the positionals. "--" ends flag parsing.
func (c *ctx) parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				c.printCommandHelp(fs)
				return nil, flag.ErrHelp
			}
			return nil, errs.New(errs.Usage, "run `atask "+fs.Name()+" -h` for usage", "%s", err)
		}
		rest := fs.Args()
		// fs.Parse stops at the first positional, or right after "--".
		if n := len(args) - len(rest); n > 0 && args[n-1] == "--" {
			pos = append(pos, rest...)
			break
		}
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	switch c.format {
	case "text", "tsv", "json":
	default:
		return nil, errs.New(errs.Usage, "use --format text, tsv or json", "unknown format %q", c.format)
	}
	return pos, nil
}

// given lists the flags that were set on the command line.
func given(fs *flag.FlagSet) map[string]bool {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

// strFlag registers one string flag under several names (-s, --status).
func strFlag(fs *flag.FlagSet, usage string, names ...string) *string {
	p := new(string)
	for _, n := range names {
		fs.StringVar(p, n, "", usage)
	}
	return p
}

// listFlag collects a flag that may be repeated (-l a -l b).
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func listVar(fs *flag.FlagSet, usage string, names ...string) *listFlag {
	p := new(listFlag)
	for _, n := range names {
		fs.Var(p, n, usage)
	}
	return p
}

func (c *ctx) printHelp(w io.Writer) {
	fmt.Fprintln(w, "atask — a small task list for agents and humans, backed by SQLite")
	fmt.Fprintln(w)
	for _, cmd := range commands {
		if cmd.hidden {
			continue
		}
		if g, ok := helpGroups[cmd.name]; ok {
			if cmd.name != commands[0].name {
				fmt.Fprintln(w)
			}
			fmt.Fprintln(w, g)
		}
		fmt.Fprintf(w, "  atask %s\n", cmd.usage)
		fmt.Fprintf(w, "      %s\n", cmd.summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Statuses: open (to do), waiting (for an answer), review (for a check), done, cancelled;")
	fmt.Fprintln(w, "  [status] in config.toml adds parked ones (put aside, not in the default list): atask statuses")
	fmt.Fprintln(w, "Labels: [labels] in config.toml can list the labels that may be used, with what each is for: atask labels")
	fmt.Fprintln(w, "Assignees: the assignee is whoever has the turn now; [assignees] in config.toml can list the names that may be")
	fmt.Fprintln(w, "  used, each a person or an agent: atask assignees")
	fmt.Fprintln(w, "Item numbers: <n> is atask-12 or 12. Text for people writes atask-12 (not #12, which reads as a GitHub")
	fmt.Fprintln(w, "  pull request); add, post, tsv and json give the bare number for scripts.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags (before or after the command):")
	fmt.Fprintln(w, "  --db <path>      database file or workspace directory (else ATASK_DB, .atask/ upwards, $XDG_DATA_HOME/atask)")
	fmt.Fprintln(w, "  --format <fmt>   text (default), tsv or json")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Exit codes: 0 ok, 1 usage, 2 not found, 3 wrong state, 4 refused by policy")
}

func (c *ctx) printCommandHelp(fs *flag.FlagSet) {
	for _, cmd := range commands {
		if cmd.name != fs.Name() {
			continue
		}
		fmt.Fprintf(c.stdout, "Usage: atask %s\n  %s\n", cmd.usage, cmd.summary)
		// One line per flag; the names given for one flag (-m, --note) share it.
		var groups [][]*flag.Flag
		fs.VisitAll(func(f *flag.Flag) {
			if f.Name == "db" || f.Name == "format" {
				return // global flags are described by `atask help`
			}
			for i, g := range groups {
				if g[0].Value == f.Value {
					groups[i] = append(g, f)
					return
				}
			}
			groups = append(groups, []*flag.Flag{f})
		})
		if len(groups) == 0 {
			return
		}
		fmt.Fprintln(c.stdout, "Flags:")
		for _, g := range groups {
			names := make([]string, len(g))
			for i, f := range g {
				names[i] = flagName(f.Name)
			}
			sort.SliceStable(names, func(i, j int) bool { return len(names[i]) < len(names[j]) })
			fmt.Fprintf(c.stdout, "  %-18s %s\n", strings.Join(names, ", "), g[0].Usage)
		}
		return
	}
}

func flagName(n string) string {
	if len(n) == 1 {
		return "-" + n
	}
	return "--" + n
}

func cmdHelp(c *ctx, args []string) error {
	c.printHelp(c.stdout)
	return nil
}

func cmdVersion(c *ctx, args []string) error {
	fmt.Fprintln(c.stdout, "atask", buildVersion())
	return nil
}

// open finds the workspace, loads its config and opens the database.
func (c *ctx) open() error {
	if err := c.loadConfig(); err != nil {
		return err
	}
	st, err := openStore(c.ws.DB)
	if err != nil {
		return err
	}
	if c.shadow != nil {
		st.DenyWrites(c.shadow)
	}
	c.st = st
	return nil
}

// openStore opens the database; one in the 0.x format is left untouched and
// reported as "wrong state" (exit code 3).
func openStore(path string) (*store.Store, error) {
	st, err := store.Open(context.Background(), path)
	var ve *store.VersionError
	switch {
	case err == nil:
		return st, nil
	case errors.As(err, &ve) && ve.Old():
		return nil, errs.New(errs.State, "run `atask migrate` to see what would be moved, then `atask migrate --apply`", "%s", err)
	case errors.As(err, &ve):
		return nil, errs.New(errs.Usage, "use a newer atask, or another database (--db)", "%s", err)
	}
	return nil, err
}

func (c *ctx) loadConfig() error {
	ws, err := config.Find(config.FindInput{Flag: c.db, Env: c.env, Cwd: c.cwd, HomeDir: c.home})
	if err != nil {
		return errs.New(errs.Usage, "run `atask init` or pass --db", "%s", err)
	}
	c.ws = ws
	if other, ok := config.Shadowed(ws, c.cwd); ok {
		c.shadow = errs.New(errs.Policy,
			fmt.Sprintf("a test or a sample: unset ATASK_DB (or pass --db %s); to write to ATASK_DB's database from here, pass --db \"$ATASK_DB\"", other.Dir),
			"refused to write: ATASK_DB points to %s, but the current directory has its own workspace %s", ws.DB, other.Dir)
		c.shadowWarn = fmt.Sprintf("read %s (ATASK_DB), not the workspace of the current directory %s; writes from here are refused", ws.DB, other.Dir)
	}
	cfg, _, err := config.Load(ws.Config)
	if err != nil {
		return errs.New(errs.Usage, "fix the file or remove it to use the defaults", "config: %s", err)
	}
	c.cfg = cfg
	for _, w := range cfg.Warnings {
		fmt.Fprintf(c.stderr, "atask: warning: %s: %s\n", ws.Config, w)
	}
	if role := c.actor(); role != "" {
		if like := cfg.SimilarRole(role); like != "" {
			fmt.Fprintf(c.stderr, "atask: warning: role %q is not in [policy.roles], so it has no limits; did you mean %q?\n", role, like)
		}
	}
	return nil
}

func (c *ctx) actor() string {
	if c.cfg.Identity.RoleEnv != "" {
		if v := c.env[c.cfg.Identity.RoleEnv]; v != "" {
			return v
		}
	}
	return c.cfg.Identity.DefaultRole
}

// items returns the service that performs writes as the acting role.
func (c *ctx) items() *item.Service {
	thread, _ := c.thread("") // may be unknown: only reports use it
	return &item.Service{Store: c.st, Config: c.cfg, Actor: c.actor(), Thread: thread, Now: c.app.Now, BeforeWrite: c.dailyBackup}
}

func (c *ctx) thread(flagValue string) (string, error) {
	return item.ResolveThread(c.cfg, item.ThreadInput{Flag: flagValue, Env: c.env, Cwd: c.cwd, Home: c.home})
}
