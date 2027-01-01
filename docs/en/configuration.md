# Configuration

[日本語](../ja/configuration.md) · Other pages: [commands](commands.md) · [items](items.md) ·
[roles and limits](roles.md) · [working in several sessions](workflow.md) · [scripting](scripting.md)

- [Where the data lives](#where-the-data-lives) · [Environment variables](#environment-variables) ·
  [Backups](#backups)
- [config.toml](#configtoml): [`[identity]`](#identity) · [`[thread]`](#thread) · [`[post]`](#post) ·
  [`[policy]`](#policy) · [`[outbound]`](#outbound)
- [Mistakes in the file](#mistakes-in-the-file) · [Settings written for an old atask](#settings-written-for-an-old-atask)

## Where the data lives

A **workspace** is a directory that holds the database and the config file:

```
.atask/
  atask.db        the database (SQLite; atask.db-wal and atask.db-shm appear next to it while it is in use)
  config.toml     the config (optional)
  backups/        copies of the database
```

atask looks for the workspace in this order and uses the first that applies:

| # | Source | `found by` | |
|---|--------|-----------|---|
| 1 | `--db <path>` | `flag` | A workspace directory, or a database file (then the config is the `config.toml` next to that file). A relative path is taken from the current directory |
| 2 | `ATASK_DB` | `env` | The same as `--db` |
| 3 | `.atask/` in the current directory or the nearest parent that has one | `search` | Like `.git` |
| 4 | `$XDG_DATA_HOME/atask/`, by default `~/.local/share/atask/` | `xdg` | When nothing else is found |

`atask config show` tells which one is in use:

```console
$ atask --db ~/cfg/star config show | head -3
workspace: ~/cfg/star (found by flag)
database:  ~/cfg/star/atask.db
config:    ~/cfg/star/config.toml
$ ATASK_DB=~/cfg/star/atask.db atask config show | head -3
workspace: ~/cfg/star (found by env)
database:  ~/cfg/star/atask.db
config:    ~/cfg/star/config.toml
$ cd / && atask config show | head -3
workspace: ~/.local/share/atask (found by xdg)
database:  ~/.local/share/atask/atask.db
config:    ~/.local/share/atask/config.toml (not found; using defaults)
```

`atask init [dir]` creates `.atask/` in a directory (the current one by default), so that every command run in
that directory or below finds it. Without `init`, the first command that needs the database creates it where the
list above points (in `~/.local/share/atask/`, or at the `--db` path).

Keep the database on a local disk: SQLite's WAL mode can break on network drives and in file-sync folders.
Several processes may read and write at once; a writer waits up to 5 seconds for another to finish. Do not edit
the database with other tools.

### When ATASK_DB and the current directory disagree

atask refuses to write when `ATASK_DB` points to one database and the current directory has a workspace of its
own: `.atask/` in the current directory, or one inside the directory that holds `ATASK_DB`'s workspace. Every
command that changes something, `atask web` and `atask migrate --apply` exit with 4 and say why; reads go on with
a warning on stderr. This is what happens when a test or a sample script runs `atask init .` in a fresh
directory while the session's `ATASK_DB` still points to the real database. `--db` is never checked.

```console
$ echo "$ATASK_DB"
~/work/.atask
$ cd ~/work/repo/sample && atask init . && atask add 'sample item'
atask: refused to write: ATASK_DB points to ~/work/.atask/atask.db, but the current directory has its own workspace ~/work/repo/sample/.atask
  hint: a test or a sample: unset ATASK_DB (or pass --db ~/work/repo/sample/.atask); to write to ATASK_DB's database from here, pass --db "$ATASK_DB"
```

A workspace found further up, outside `ATASK_DB`'s tree, is not reported: a test that set `ATASK_DB` to a
temporary database and runs below the real workspace is fine. Not caught either: a script that has no workspace
of its own and leaves `ATASK_DB` as it is. That is what the next section is for.

### Tests, samples and screenshots

Give each test, sample or screenshot its own temporary workspace, and make every call use it. Do not inherit the
session's variables: `ATASK_DB` is the real database, and `ATASK_THREAD` and `ATASK_ROLE` put the sample items in
the session's thread and under its role's limits.

```sh
unset ATASK_DB ATASK_THREAD ATASK_ROLE
dir=$(mktemp -d)
atask init "$dir"
export ATASK_DB="$dir/.atask"     # or --db "$dir/.atask" on every call
atask add 'sample item'
atask web --no-open               # a screenshot: the same ATASK_DB
```

In Go tests, pass the environment and the working directory explicitly (as `cli.Run` takes them) instead of
reading the process's.

## Environment variables

| Variable | Meaning |
|----------|---------|
| `ATASK_DB` | The workspace directory or database file (after `--db`) |
| `XDG_DATA_HOME` | Where the fallback workspace is: `$XDG_DATA_HOME/atask/` |
| `HOME` | For the default of `XDG_DATA_HOME` (`~/.local/share`) and for writing the working directory as `~/…` when thread rules are matched |
| `ATASK_ROLE` | The acting role. The name of this variable is `[identity] role_env` |
| `ATASK_THREAD` | The current thread. The name of this variable is `[thread] env` |

## Backups

- Before the first write of each day atask copies the database to `backups/atask-<yyyyMMdd>.db`. The newest 14
  of these are kept and older ones are removed. If the copy fails, a warning is printed and the write goes on.
- `atask backup` makes a copy now: `backups/atask-<yyyyMMdd-HHmmss>.db`. These are never removed.

To restore, stop what is writing, and put a copy in place of `atask.db` (remove `atask.db-wal` and
`atask.db-shm` with it).

## config.toml

The file is optional and every key has a default. `atask init` writes one in which every line is a comment.
Keys that are not written keep their defaults. `atask config show` prints the effective config.

All keys and their defaults:

| Key | Default | Meaning |
|-----|---------|---------|
| `[identity] role_env` | `"ATASK_ROLE"` | The environment variable that holds the acting role. `""`: no variable is read |
| `[identity] default_role` | `"human"` | The role when that variable is not set or empty. Must not be empty |
| `[thread] env` | `"ATASK_THREAD"` | The environment variable that holds the current thread. `""`: no variable is read |
| `[[thread.rules]]` `pattern`, `template` | no rules | Rules that derive the thread from the working directory |
| `[post] <name> = { status = "…", assignee = "…" }` | the six presets below | What `atask post <name>` creates |
| `[status.<name>] kind`, `desc` | the five built-in statuses with their descriptions | Statuses added as `parked`, and the descriptions `atask statuses` shows |
| `[policy] guard_labels` | `[]` | Labels that protect an item from `guarded` roles |
| `[policy.roles.<role>] deny` | `[]` | Operations the role may not do |
| `[policy.roles.<role>] ask` | `""` | Text shown as the hint when an operation is refused |
| `[policy.roles.<role>] guarded` | `false` | Whether the role is bound by `guard_labels` |
| `[labels]` `how_to_add`, `names`, `groups`, `deny` | no `[labels]`: any label | The labels items may carry, each with what it is for and who puts it on |
| `[assignees]` `how_to_add`, `names`, `shapes` | no `[assignees]`: any name, all agents | The assignee names that may be used, each a person or an agent with what it is for |
| `[outbound] words`, `patterns`, `exempt_repos`, `skip_tools` | `[]` | Read by the agent plugin's outbound guard; atask checks every [report](items.md#report) against `words` and `patterns` |
| `[outbound] always_words_file` | `""` (none) | A local file of words refused everywhere, exempt repositories included; read by the outbound guard and the [report](items.md#report) check |

The defaults, as a file:

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"
# no [[thread.rules]]

[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting" }
request  = { status = "waiting" }
blocker  = { status = "waiting" }
done     = { status = "review" }

[status.open]
desc = "To do: the assignee moves it forward."
# … one table for each of waiting, review, done and cancelled; no parked status

[policy]
guard_labels = []
# no [policy.roles.*]: every role may do everything

# no [labels]: any label may be put on an item

# no [assignees]: any assignee may be used, and every assignee counts as an agent
```

### `[identity]`

Who is acting. The role is the value of the variable named by `role_env`; when that is not set or empty, it is
`default_role`. The role is

- stored as the author of every comment the command writes, and
- looked up in `[policy.roles.<role>]` to decide what the command may do ([roles and limits](roles.md)).

A role is only a name: nothing checks that the variable tells the truth.

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "lead"       # a shell without ATASK_ROLE acts as lead
```

### `[thread]`

How the **current thread** is found when `--thread` is not given ([items](items.md#thread)): first the
variable named by `env`, then the rules.

Each `[[thread.rules]]` entry has

- `pattern`: a regular expression (Go / RE2 syntax) matched against the working directory, with the home
  directory written as `~`. It matches anywhere unless anchored with `^`.
- `template`: the thread name, in which `{name}` is replaced by the named group `(?P<name>…)` of the pattern.

Rules are tried in the order they are written; the first that matches and gives a non-empty name wins.

```toml
[thread]
env = "ATASK_THREAD"

# work outside a repository: ~/work/task/[yyyy-MM-dd/]<task>/… → task__<task>
[[thread.rules]]
pattern  = '^~/work/task/(?:\d{4}-\d{2}-\d{2}/)?(?P<task>[^/]+)'
template = "task__{task}"

# a git worktree per task: ~/work/<repo>/<task>/… → <repo>__<task>
[[thread.rules]]
pattern  = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'
template = "{repo}__{task}"
```

### `[post]`

What `atask post <name>` creates: an item with this `status` and `assignee`, labelled `<name>`.

- `status` is required: `open`, `waiting`, `review`, `done`, `cancelled`, or a status added in `[status]`.
- `assignee` is optional (default: empty). Write it to say whose turn the item is: with
  `assignee = "lead"`, `atask ls -a lead` is the coordinator's list.
- The name must be a valid label and must not be `keep`.
- **Writing `[post]` replaces the six built-in presets as a whole.** Write every preset you want to keep. The
  order in the file is the order in which names are listed and looked up.
- Presets whose status is `waiting` or `review` are the ones that "wait": `awaiting` reports their name, and
  `counts` counts the items that carry their label.

```toml
[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting", assignee = "lead" }
request  = { status = "waiting", assignee = "lead" }
blocker  = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }
note     = { status = "open" }      # your own: atask post note "…" files an open item labelled note
```

### `[status]`

The statuses items may be given, with a description of each. What the statuses do is in
[items](items.md#status).

```toml
[status.open]                 # built in: only desc
desc = "To do; the assignee moves it forward"

[status.backlog]              # added: kind and desc
kind = "parked"
desc = "Not now; moved back with atask edit <n> -s open"

[status.blocked]
kind = "parked"
desc = "Waits for another item to finish"
```

- The five **built-in** statuses (`open`, `waiting`, `review`, `done`, `cancelled`) are always there and take
  only `desc`. Without it, atask's own description applies ([items](items.md#status)).
- An **added** status needs `kind = "parked"` (the only kind for now: put aside, not finished, not waiting for
  an answer, not in the default lists) and `desc` (what it is for: who puts items there and who takes them out).
- The name is written like a label: one word of at most 40 characters, without commas, not starting with `-`,
  `+` or `@`. `unfinished`, `closed` and `all` are taken by the status filter of `atask web`.
- Added statuses are listed after the built-in ones, in file order (`atask statuses`, `atask web`, the hint of a
  refused status).
- Taking a status out of the file does not change the items that have it; see
  [a status config.toml no longer lists](items.md#a-status-configtoml-no-longer-lists).

### `[policy]`

What each role may not do. The whole of it is described in [roles and limits](roles.md); the keys are:

```toml
[policy]
guard_labels = ["feature"]      # items with one of these labels are protected from guarded roles

[policy.roles.worker]
deny    = ["add", "cancel", "reopen"]   # operations: add, post, edit, done, cancel, reopen, comment, keep-open, report; "*" is all
ask     = "ask the lead"                # shown as the hint when something is refused
guarded = true                          # bound by guard_labels
```

Roles that have no `[policy.roles.<role>]` section may do everything.

### `[labels]`

The labels items may carry, each with a description, so that every label on an item says what it is for. Without
`[labels]` any label may be used (as before). With it, `add -l`, `edit -l` and adding a label in `atask web`
refuse every label that is not allowed. How the check and the commands work is in [items](items.md#labels) and
[`atask labels`](commands.md#labels).

```toml
[labels]
# the last part of the hint when a label is refused: how labels are added here
how_to_add = "repos and series: atask labels add <group> <name> -d '<what it is for>'; other labels: ask the lead"

[labels.names]                      # labels one by one (rarely added)
kaizen  = { desc = "a note on how the work is done", by = "lead" }
release = { desc = "in the scope of the next release", by = "designer" }

[[labels.groups]]                   # a kind of label; the names are registered with atask labels add
name     = "repo"
desc     = "the repository the item is about (owner/<name>)"
by       = "lead, designer"
register = ["lead", "designer"]     # the roles that may register names in the group

[[labels.groups]]
name     = "series"
desc     = "a series of tickets (one design document each)"
by       = "designer"
register = ["designer", "lead"]

[labels.deny]                       # refused; the value is the hint
backlog = "backlog is a status: atask edit <n> -s backlog"
ready   = "leave the item open instead"
```

What is allowed:

- the labels of `[labels.names]`;
- the names **registered** in a group of `[[labels.groups]]` (`atask labels add <group> <name> -d '<desc>'`; kept
  in the database, with the description);
- the labels atask gives a meaning to: the `[post]` names, `guard_labels` and `keep`. They are allowed without
  being listed and come with a description of atask's own; a `[labels.names]` entry gives them yours instead.

`[labels.deny]` is looked at first: a denied label is refused with its value as the hint. Any other label is
refused with a hint built from a near name (a typo), the command that registers it (when your role is in the
`register` of a group) and `how_to_add`.

- `desc` is required and `by` (who puts the label on) optional, both one line. A group needs `name`, `desc` and a
  non-empty `register`. Names are written like labels (one word of at most 40 characters, without commas, not
  starting with `-`, `+` or `@`).
- Labels are never allowed by a pattern: a new repository or series is one `atask labels add`, with a
  description, by a role of the group's `register`.
- Taking a label out of `[labels]` does not change the items that have it: they keep it, `ls -l` finds them and
  `--unlabel` takes it off. `atask labels --prune` lists such labels and, with `--apply`, takes them off every
  item.

### `[assignees]`

Who an item is waiting for. The assignee is whoever has the turn now; an item that just sits there has no
assignee ([items](items.md#assignee)). `[assignees]` lists the names that may be used, each a **person** or an
**agent**, with what it is for. Without it any name may be used (as before) and every assignee counts as an
agent.

```toml
[assignees]
# the last part of the hint when a name is refused: how names are added here
how_to_add = "ask the coordinator to add the name to [assignees] in config.toml"

[assignees.names]                   # fixed names
user = { kind = "person", desc = "The human: does it (open) or answers it (waiting, review)" }
lead = { kind = "agent",  desc = "The coordinator: answers, checks and hands out work" }

[[assignees.shapes]]                # names made of parts
shape = "worker:{repo}/{task}"      # {part}: one or more characters other than "/" and white space
kind  = "agent"
desc  = "A worker session that has the item in hand"
```

- `kind` is `"person"` or `"agent"` (the default). [`atask board`](commands.md#board) puts a person's items under
  "Waiting for people", [`atask ls --who`](commands.md#ls) filters by kind, and `atask web` opens on Now when
  there is a person.
- **Coordinators** (the Map view of [`atask web`](commands.md#web) shows their open items apart from the work in
  progress) are the fixed agent names that [`[post]`](#post) sends reports to. When it names none, every fixed agent
  name is one if there is a shape of kind agent, and nobody is without such a shape.
- `desc` is required, one line. A name is one line without tabs, not empty and without spaces at either end. In a
  shape, `{part}` is a name of letters, digits, `_` and `-`; it matches one or more characters other than `/`
  and white space, so `worker:{repo}/{task}` allows `worker:atask/board` but not `worker:a/b/c` or
  `worker:a b/c`. A fixed name comes before the shapes (it decides the kind when both match). A shape written
  twice is an error.
- `[assignees]` with neither `names` nor `shapes` is an error (no name could be used); remove the table to allow
  any name.

What it stops:

- `add -a` and `edit -a` with a name that is neither a fixed name nor has a shape: exit code 1, with a hint built
  from a near name (a typo), the allowed names and shapes, `-a "" clears the assignee` and `how_to_add`. `-a ""`
  is always allowed.
- a `[post]` preset whose `assignee` is not allowed: the config is refused when it is read.

It does not look at the names items already have: other changes to such an item (status, labels, …) go on
working, and only `-a` is checked. `atask assignees` lists the names in use that are not allowed, and
`atask assignees rename <from> <to> --apply` gives their items an allowed name. The check has nothing to do with
the roles of `[policy]`.

### `[outbound]`

atask checks every [report](items.md#report) against `words`, `patterns` and the always-words file before writing it. The Claude Code plugin's outbound guard reads the section from `atask config show
--format json` to keep local work information out of text sent to outside services (GitHub, mail, documents,
other task trackers). The plugin finds item numbers, `#N`, the thread name and the `[post]` labels on its own;
these keys add what only you know.

```toml
[outbound]
words        = ["~/work/", "_notes/"]   # fixed strings, matched ignoring case
patterns     = ['kaizen *#?[0-9]+']     # regular expressions (also POSIX ERE: no (?i), \d, \b or lookaround)
exempt_repos = ["me/handbook"]          # owner/repo about this workflow: only item numbers are checked there
skip_tools   = ['^mcp__playwright__']   # tool names (regular expressions) that are not looked at
always_words_file = "~/.config/atask/outbound-always.txt"   # words refused in every repository (see below)
```

The guard also stops item numbers that a `git commit` or `git push` adds to files, in every repository (exempt ones
too). These keys do not change that; the plugin's README says how to write an item number as an example.

#### Words refused everywhere: `always_words_file`

Some words must never go out, not even to a repository in `exempt_repos`: personal names, for example. Put them in a
local file and write only its path in the config, so the list stays out of the config and of any repository that
shares it:

```text
# one word per line; blank lines and lines that start with # are left out
Jane Example
例野花子
```

- The path is absolute or starts with `~/` (anything else is a config mistake). When the file does not exist or
  cannot be read, nothing changes.
- A word is found anywhere in the text (also inside a longer word), ignoring ASCII case. Full-width ASCII letters,
  digits and symbols (`Ｊａｎｅ`) are read as ASCII, both in the file and in the text. Kana and kanji are compared as
  written; spaces around a word in the file are dropped.
- The guard looks for these words in everything it checks (pull requests, issues, comments, commit messages,
  `git push`, `curl`, `mcp__` tools, web searches, artifacts), in every repository, `exempt_repos` included. The
  tools in `skip_tools` are still left alone, and file contents (what `git commit` adds) are not looked at.
- The refusal names the line of the file, not the word (`word from the file of [outbound] always_words_file …:
  line 2`), so the word does not end up in logs or in reports that quote the message.
- `atask report` checks the report against the same file.

## Mistakes in the file

A config that cannot be used stops every command that reads it with exit code 1 (`atask help` and
`atask version` still work):

```console
$ atask --db ~/cfg/typo-op config show
atask: config: /home/you/cfg/typo-op/config.toml: policy.roles.worker.deny: unknown operation "edti" (known: add, post, edit, done, cancel, reopen, comment, keep-open, report, *)
  hint: fix the file or remove it to use the defaults
```

| Mistake | Message (after `config: <file>:`) |
|---------|-----------------------------------|
| Invalid TOML | the parser's message |
| An unknown name in `deny` | `policy.roles.<role>.deny: unknown operation "…" (known: …)` |
| A preset with a missing or unknown status | `post.<name>: status must be one of open, waiting, review, done, cancelled (got "…")` (with the added statuses in the list) |
| `kind` on a built-in status | `status.open: a built-in status takes only desc (remove kind)` |
| An added status without `kind`, with another kind, or without `desc` | `status.<name>: kind is required (kind = "parked")`, `status.<name>: unknown kind "…" (known: parked)`, `status.<name>: desc is required (what the status is for)` |
| A status name that is not written like a label, or is `unfinished`, `closed` or `all` | `status.<name>: a status is named like a label: …`, `status.all: "all" is reserved (atask web filters by unfinished, closed, all)` |
| A preset named `keep` | `post.keep: the label "keep" is reserved for keep-open` |
| A preset name or guard label that is not a valid label | `post: the name is used as a label: …`, `policy.guard_labels: label "…" must not contain spaces or commas` |
| A rule without `pattern` or `template`, or with a bad regular expression | `thread.rules[<i>]: …` |
| `{name}` in a template without such a group in the pattern | `thread.rules[<i>]: template refers to {name}, which is not a named group in the pattern` |
| `default_role = ""` | `identity.default_role must not be empty` |
| A label without `desc`, or written in both `names` and `deny` | `labels.names.<name>: desc (what the label is for) is required`, `labels: "<name>" is in both labels.names and labels.deny` |
| A group without `name`, `desc` or `register`, with an empty role, or defined twice | `labels.groups[<i>]: name is required`, `labels.groups.<name>: register is required (…)`, `labels.groups.<name>: register has an empty role`, `labels.groups.<name>: the group is defined twice` |
| A `[post]` name, a guard label or `keep` in `deny` | `labels.deny.<name>: the label is a [post] name, so it cannot be denied` (`in policy.guard_labels`, `used by keep-open`) |
| A blank word, a bad regular expression, `(?i)` or `\d` in a pattern, a repository that is not owner/repo | `outbound.<key>[<i>]: …` |
| An `always_words_file` that is not absolute and does not start with `~/` | `outbound.always_words_file: must be an absolute path or start with ~/ (got "…")` |

**Warned, not stopped:** a section or key that atask does not know is ignored, and every command prints
`atask: warning: <file>: unknown config key "policy.role.worker" is ignored` on stderr (exit code unchanged, so an
existing file keeps working). `[policy.role.worker]` (for `roles`) or `defaultrole = "lead"` change nothing, and
the role then has no limits — hence the warning. The sections of an old atask (`[ticket]`, `[history]`, `[import]`,
`[messages]`, `[inbox]`) are not reported. A role name that is close to a configured role (one or two edits away)
is warned about too: `ATASK_ROLE=wroker` prints `role "wroker" is not in [policy.roles], so it has no limits; did
you mean "worker"?`. Any other unlisted role (the coordinator) is normal and silent. After editing the file, look
at `atask config show` and try one refused command as each role.

## Settings written for an old atask

A config written for atask from before December 2026 is still read, for one version:

- `[inbox] kinds = [{ name = "…", awaits_reply = true }, …]` is read as `[post]` when there is no `[post]`:
  kinds that await a reply become `waiting` (the kind `done` becomes `review`), the others `done`.
- Old operation names in `deny` are mapped: `entry.post` → `post`; `entry.resolve`, `entry.close` → `done`;
  `entry.reopen` → `reopen`; `entry.*` → `post`, `done`, `reopen`; `thread.keep-open`, `thread.*` →
  `keep-open`; `todo.add` → `add`; `todo.set` → `edit`; `todo.done` → `done`; `todo.cancel`, `todo.merge` →
  `cancel`; `todo.*` → `add`, `edit`, `done`, `cancel`, `reopen`. Names starting with `ticket.` are ignored.
- The sections `[ticket]`, `[history]`, `[import]` and `[messages]` are skipped.

`atask config show` prints the result in the current form:

```console
$ cat ~/cfg/legacy/config.toml
[inbox]
kinds = [
  { name = "question", awaits_reply = true },
  { name = "done", awaits_reply = true },
  { name = "note", awaits_reply = false },
]
[policy.roles.worker]
deny = ["todo.*", "entry.resolve", "ticket.status", "thread.keep-open"]
[ticket]
dir = "tickets"
$ atask --db ~/cfg/legacy config show
workspace: ~/cfg/legacy (found by flag)
database:  ~/cfg/legacy/atask.db
config:    ~/cfg/legacy/config.toml
role:      human
thread:    (none)

[identity]
role_env = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"

[post]
question = { status = "waiting" }
done = { status = "review" }
note = { status = "done" }

[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen", "keep-open"]
```
