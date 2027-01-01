# Commands

[日本語](../ja/commands.md) · Other pages: [items](items.md) · [configuration](configuration.md) ·
[roles and limits](roles.md) · [working in several sessions](workflow.md) · [scripting](scripting.md)

Every command of atask, with every flag. The outputs on this page were produced by running the commands in a
fresh workspace (`~/work`), in the order shown.

- [Conventions](#conventions)
- Everyday: [add](#add) · [ls](#ls) · [board](#board) · [show](#show) · [edit](#edit) · [done](#done) · [cancel](#cancel) ·
  [reopen](#reopen) · [comment](#comment) · [report](#report)
- Talking between sessions: [post](#post) · [keep-open](#keep-open)
- Other: [web](#web) · [init](#init) · [config show](#config-show) · [statuses](#statuses) · [labels](#labels) · [assignees](#assignees) · [backup](#backup) · [migrate](#migrate) ·
  [awaiting](#awaiting) · [counts](#counts) · [open-count](#open-count) · [keep](#keep) ·
  [version](#version) · [help](#help)
- [Old command names](#old-command-names)

## Conventions

| | |
|---|---|
| Global flags | `--db <path>` (a database file or a workspace directory; see [configuration](configuration.md#where-the-data-lives)) and `--format text\|tsv\|json` (default `text`; see [scripting](scripting.md)). Both may be written before or after the command name. |
| Where flags go | Anywhere: before, between or after the positional arguments. `--` ends the flags, so a title that starts with `-` is written `atask add -- "-v flag needs a description"`. |
| Short and long names | `-b` = `--body`, `-s` = `--status`, `-a` = `--assignee`, `-p` = `--priority`, `-l` = `--label`, `-m` = `--note`. The help shows only the short ones. |
| Item numbers | `atask-12` or `12` (`#12`, the old way, is still read for now). Text for people (`show`, `ls`, errors and hints, the help, `atask web`) writes `atask-12`, so it is not taken for a GitHub pull request or issue (`#12`); what scripts read (the number a write prints, `tsv`, `json`, `awaiting`) stays the bare number. A command that changes an item takes exactly one number, except [`done`](#done) and [`cancel`](#cancel), which take several; only [`labels merge` and `labels --prune`](#labels) change the labels, and [`assignees rename`](#assignees) the assignees, of many items at once (with `--apply`). |
| What a write prints | The number of the item, on one line (`{"id": 12}` with `--format json`). |
| Help | `atask help` (or `atask` alone) lists the commands; `atask <command> -h` prints its usage line, summary and flags. |
| Errors | One line on stderr, `atask: <message>`, followed by `  hint: <what to do>`, and an [exit code](scripting.md#exit-codes) from 1 to 4. |
| Who is acting | The role: the value of the environment variable named by `[identity] role_env` (default `ATASK_ROLE`), else `default_role` (default `human`). It is stored as the author of comments and decides what the [policy](roles.md) allows. |

## add

Adds an item and prints its number.

```
atask add <title> [-b <text>|--body-file <path|->] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]']
```

| Flag | Meaning | Default |
|------|---------|---------|
| `<title>` | One line; must not be empty | required |
| `-b`, `--body <text>` | The description | empty |
| `--body-file <path\|->` | Read the description from a file, or from stdin with `-`. Trailing newlines are dropped. Cannot be combined with `-b` | |
| `-s`, `--status <status>` | `open`, `waiting`, `review`, `done`, `cancelled`, or a status added in `[status]` of config.toml ([statuses](#statuses)) | `open` |
| `-a`, `--assignee <who>` | Whose turn it is; any one-line text without tabs | empty |
| `-p`, `--priority <n>` | 1 or more, the smaller the higher; `0` means none | `0` |
| `-l`, `--label <a,b>` | Labels, separated by commas or by repeating the flag | none |
| `--thread <name>` | The thread (piece of work) it belongs to | none |
| `--due <day>` | The [due date](items.md#due-date), `yyyy-MM-dd` | none |
| `--link '<url>'`, `--link '<url> <name>'` | A [link](items.md#links): an http or https address, and a short name after a space if you like. Repeat the flag for more (a comma is part of the URL or the name) | none |

`add` does **not** use the current thread: an item gets a thread only when `--thread` is given. (`post` is the
command that files an item under the session's thread.)

```console
$ atask add "Write the release notes" -l docs -a alice -p 1
1
$ atask add "Update the CI image" -a bob
2
$ atask add "Fix the typo in the README" -b "Summarize the changes in v1.2" -s waiting -a alice -p 2 -l docs,small --thread web__readme
3
$ printf '%s\n' "- target: v1.2
- due: Friday" | atask add "Summarize the changes in v1.2" --body-file - --label docs --label release
4
$ atask add -- "-v flag needs a description"
5
$ atask add "Write the release notes" --format json
{
  "id": 6
}
```

Refused with exit code 1: an empty or multi-line title, an unknown status, a negative priority, `-b` together
with `--body-file`, a label that is empty, has a space or a comma in it, starts with `-`, `+` or `@`, or is
longer than 40 characters, a due date that is not a day, and a link that is not http or https or carries a user
name or a password.

```console
$ atask add x -s finished
atask: unknown status "finished"
  hint: statuses: open, waiting, review, done, cancelled (see: atask statuses)
$ atask add x -l 'two words'
atask: label "two words" must not contain spaces or commas
  hint: a label is one word like docs or review; give several as a,b or repeat the flag
$ atask add x --due 2026-02-30
atask: bad due date "2026-02-30"
  hint: write the day as yyyy-MM-dd; "" takes it off
$ atask add x --link 'javascript:alert(1)'
atask: link "javascript:alert(1)" is not an http or https URL
  hint: give an http or https address, then a name if you like: 'https://example.com/pull/5 PR 5'
```

## ls

Lists items, one per line. Without flags: every item that is not finished (`open`, `waiting`, `review`), in
every thread.

```
atask ls [-s <status,…>] [-a <who>|--who people|agents|nobody] [-l a,b] [--thread <name>|--mine] [--all|--closed] [--since <day>] [--grep <text>] [--due-by <day>] [--sort due]
```

| Flag | Shows only |
|------|------------|
| `-s`, `--status <a,b>` | Items in one of these statuses. When given, it replaces the default and also `--all` / `--closed`. Any one-word name is accepted, also a status config.toml no longer lists; such a name prints `atask: warning: status "…" is not in config.toml (see: atask statuses)` on stderr (exit code 0) |
| `-a`, `--assignee <who>` | Items of exactly this assignee. `-a ""` selects the items without an assignee |
| `--who people\|agents\|nobody` | Items assigned to a person (a name or shape of [`[assignees]`](configuration.md#assignees) with `kind = "person"`), to anyone else (agents), or to nobody. Not together with `-a`. Without `[assignees]` nobody is a person, so `people` lists nothing |
| `-l`, `--label <a,b>` | Items that have **every one** of these labels |
| `--thread <name>` | Items of this thread, ordered by number |
| `--mine` | Items of the current thread (from `ATASK_THREAD` or the working directory), ordered by number. Not together with `--thread` |
| `--all` | Finished items too |
| `--closed` | Only finished items (`done`, `cancelled`). Not together with `--all` |
| `--since <day>` | Items updated at or after this time: `yyyy-MM-dd`, or ISO 8601 such as `2026-11-30T09:00`, `2026-11-30T09:00:00`, `2026-11-30T09:00:00+09:00` |
| `--grep <text>` | Items with this text in the title, the description, the report or the links (ASCII case is ignored) |
| `--due-by <day>` | Items with a due date on or before this day (`yyyy-MM-dd` or `today`), so also the ones that are overdue |

| Flag | Order |
|------|-------|
| `--sort due` | The earliest due date first, items without one last; the order below within a day. Also with `--thread` and `--mine` |

The filters combine with "and".

**Order**: by priority (the smallest number first, items without one last), then the most recently updated
first. With `--thread` or `--mine`: by number, so a thread reads as a conversation. A due date does not change
this order; `--sort due` does.

**A line** is `atask-<number>  P<priority>  [status]  title  +label…  due:<day>  @assignee  (thread)`. `P…` and
`due:` appear only when the item has a priority or a due date, `[status]` only when it is not `open`, `(thread)`
only when the list is not limited to one thread. Links are left out (`show` has them). A title longer than 60 characters is cut and ends with `…`.

```console
$ atask ls
atask-1    P1 Write the release notes +docs @alice
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
atask-6       Write the release notes
atask-5       -v flag needs a description
atask-4       Summarize the changes in v1.2 +docs +release
atask-2       Update the CI image @bob
$ atask ls -s waiting,review
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
$ atask ls -a alice
atask-1    P1 Write the release notes +docs @alice
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
$ atask ls -a ''
atask-6       Write the release notes
atask-5       -v flag needs a description
atask-4       Summarize the changes in v1.2 +docs +release
$ atask ls -l docs,small
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
$ atask ls --thread web__readme
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice
$ atask ls --grep v1.2
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
atask-4       Summarize the changes in v1.2 +docs +release
```

What is due, in a list where some items have a due date:

```console
$ atask ls --due-by today --sort due
atask-3       Look at the rate limit again due:2026-12-30
atask-2       Reply to the survey due:2027-01-01 @alice
```

`--format tsv` prints twelve tab-separated columns
(`id status priority title assignee labels thread created_at updated_at closed_at due links`), and `--format json` an
array of objects that also have `body`:

```console
$ atask ls --format tsv -a alice
1	open	1	Write the release notes	alice	docs		2026-11-30T19:32:35+09:00	2026-11-30T19:32:35+09:00			
3	waiting	2	Fix the typo in the README	alice	docs,small	web__readme	2026-11-30T19:32:35+09:00	2026-11-30T19:32:35+09:00			
$ atask ls --format json -a bob
[
  {
    "id": 2,
    "status": "open",
    "priority": 0,
    "title": "Update the CI image",
    "assignee": "bob",
    "labels": [],
    "thread": "",
    "due": "",
    "links": [],
    "created_at": "2026-11-30T19:32:35+09:00",
    "updated_at": "2026-11-30T19:32:35+09:00",
    "closed_at": null,
    "body": "",
    "report": ""
  }
]
```

Nothing matches: no output, exit code 0. `--mine` where no thread can be told is an error:

```console
$ atask ls --mine
atask: cannot tell which thread to use in ~/work
  hint: pass --thread <name>, set ATASK_THREAD, or add a [[thread.rules]] entry to config.toml that matches this directory
```

## board

The unfinished items by whose turn they are, each section by assignee. The assignee is whoever has the turn
now ([items](items.md#assignee)); [`[assignees]`](configuration.md#assignees) says which names are people.

```
atask board [-l a,b] [--all]
```

| Flag | Meaning |
|------|---------|
| `-l`, `--label <a,b>` | Only items that have every one of these labels |
| `--all` | Also list the open items nobody has (text; tsv and json always have them) |

| Section | What is in it |
|---------|---------------|
| Waiting for people | Items assigned to a person: open (to do), waiting (to answer) or review (to check) |
| Waiting for an answer or a check | `waiting` and `review` items assigned to an agent, or to nobody yet |
| In progress | `open` items assigned to an agent |
| Not assigned | `open` items nobody has: counted (`--all` lists them) |
| Put aside | items in a parked status: counted by status |

The assignees come in the order `[assignees]` lists the people, then the other names by name, then nobody; the
items of one assignee in the order of `atask ls`. A person's name is marked `[person]`, a name `[assignees]`
does not allow `[not in [assignees]]`. Without a person in `[assignees]`, "Waiting for people" says so in one
line and every assigned item counts as an agent's. The output below is from the test transcript
`internal/cli/testdata/board.golden`.

```console
$ atask board
## Waiting for people: 3
  bob [person]: 1
    atask-12      [review] Check the docs
  alice [person]: 2
    atask-2    P1 [waiting] Which name?
    atask-1       Try it on the phone
## Waiting for an answer or a check: 3
  lead: 2
    atask-4       [review] Merged the fix +done (w1)
    atask-3       [waiting] May I drop the old flag? +question (w1)
  (nobody): 1
    atask-10      [waiting] A question nobody owns
## In progress: 3
  lead: 1
    atask-6       Plan the next release
  session:old [not in [assignees]]: 1
    atask-13      Old session name
  worker:parser: 1
    atask-5       Write the parser +feature (w1)
## Not assigned: 1 (open items nobody has taken yet; --all lists them)
## Put aside: backlog 1, blocked 1 (atask ls -s backlog,blocked)
```

`--format tsv` prints one line per item: the section (`people`, `answers`, `progress` or `not-assigned`), the
assignee, then the twelve columns of `atask ls --format tsv`. `--format json` prints
`{"people", "sections", "not_assigned", "parked"}`: `sections` are `{"key", "title", "desc", "count", "groups"}`,
a group is `{"assignee", "person", "allowed", "items"}`, and the items have the fields of `atask ls --format json`
without `body` and `report`. The Now view of [`atask web`](#web) is built from the same board (`GET /api/board`).

## show

Shows one item in full: its fields, the description, and the comments from the oldest.

```
atask show <n>
```

```console
$ atask show 3
atask-3 [waiting] Fix the typo in the README
assignee: alice
priority: 2
labels:   docs, small
thread:   web__readme
created:  2026-11-30T19:32:35+09:00
updated:  2026-11-30T19:32:35+09:00

Summarize the changes in v1.2
```

Fields that are empty are left out (`assignee`, `priority`, `labels`, `thread`, `due`, `link`, `closed`); each
link has its own `link:` line, the URL and then the name. The
[report](#report), when there is one, follows the description under `-- report`. Each comment follows as
`-- <role>, <time>` and its text (see [comment](#comment) for an example). `--format tsv` prints one line: the
first ten columns of `ls`, then `body`, `report`, `due` and `links`, without the comments. `--format json` prints the item with `body`,
`report` and a `comments` array (`id`, `author`, `body`, `created_at`); see [scripting](scripting.md#show).

A number that does not exist: exit code 2.

```console
$ atask show 999
atask: item atask-999 not found
  hint: list items with: atask ls --all
```

## edit

Changes one item. Only what is named by a flag changes.

```
atask edit <n> [--title …] [-b …|--body-file …] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--unlabel a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]'] [--unlink <url>]
```

| Flag | Change |
|------|--------|
| `--title <text>` | The title |
| `-b`, `--body <text>` / `--body-file <path\|->` | The description. It is **replaced as a whole** (look at it with `show` first); `-b ""` empties it |
| `-s`, `--status <status>` | The status: one of the five built-in ones or one added in `[status]` of config.toml. See below for what it needs |
| `-a`, `--assignee <who>` | The assignee; `-a ""` clears it |
| `-p`, `--priority <n>` | The priority; `-p 0` removes it |
| `-l`, `--label <a,b>` | Labels to **add** (the others stay) |
| `--unlabel <a,b>` | Labels to remove; one that is not there is ignored |
| `--thread <name>` | The thread; `--thread ""` takes the item out of its thread |
| `--due <day>` | The [due date](items.md#due-date), `yyyy-MM-dd`; `--due ""` takes it off |
| `--link '<url>'`, `--link '<url> <name>'` | A [link](items.md#links) to **add** (the others stay); repeat the flag for more. A URL the item already has keeps its place and gets the new name, if one is given |
| `--unlink <url>` | The URL of a link to remove; repeat the flag for more. One that is not there is ignored |

- At least one flag is needed (`nothing to change`, exit code 1).
- When nothing differs from what is stored, nothing is written (the update time stays); the number is printed
  all the same.
- Finished items can be edited too.
- Changing the status with `-s` also needs the permission of the command it replaces: `-s done` needs `done`,
  `-s cancelled` needs `cancel`, and moving a `done` or `cancelled` item to any other status needs `reopen`
  ([roles and limits](roles.md)). Unlike `done -m` and `cancel -m`, `edit -s` leaves no comment.
- An item whose status config.toml no longer lists can still be edited (assignee, labels …) and given a status
  of the config; `-s` with a status the config lacks is refused with exit code 1
  ([items](items.md#a-status-configtoml-no-longer-lists)).

```console
$ atask edit 1 -s waiting -a bob
1
$ atask edit 1 --title "Write the release notes (v1.2)" -p 3 -l release --unlabel docs --thread web__release
1
$ atask show 1
atask-1 [waiting] Write the release notes (v1.2)
assignee: bob
priority: 3
labels:   release
thread:   web__release
created:  2026-11-30T19:32:35+09:00
updated:  2026-11-30T19:32:35+09:00
$ atask edit 1 -a '' -p 0 --thread ''
1
$ atask edit 1
atask: nothing to change: give at least one of --title, -b, -s, -a, -p, -l, --unlabel, --thread, --due, --link, --unlink
  hint: run `atask edit -h` for usage
```

A due date and links, on another item:

```console
$ atask add "Update the parser library" --due 2027-01-08 --link 'https://github.com/example/web/pull/19 PR 19'
1
$ atask edit 1 --due 2027-01-15 --link https://github.com/example/web/actions/runs/1
1
$ atask show 1
atask-1 [open] Update the parser library
due:      2027-01-15
link:     https://github.com/example/web/pull/19 PR 19
link:     https://github.com/example/web/actions/runs/1
created:  2027-01-01T12:40:00+09:00
updated:  2027-01-01T12:40:00+09:00
$ atask edit 1 --due '' --unlink https://github.com/example/web/pull/19
1
```

## done

Finishes items: the status becomes `done` and the closing time is recorded.

```
atask done <n>... [-m <note>]
```

| Flag | Meaning |
|------|---------|
| `-m`, `--note <text>` | A note, kept as a comment written by the acting role. Optional |

- An item that is already `done` is left alone: nothing is written, **the note included**, and the command
  still succeeds (exit code 0).
- A `cancelled` item becomes `done`.

```console
$ atask done 1 -m "published"
1
$ atask show 1
atask-1 [done] Write the release notes (v1.2)
labels:   release
created:  2026-11-30T19:32:35+09:00
updated:  2026-11-30T19:32:36+09:00
closed:   2026-11-30T19:32:36+09:00

-- human, 2026-11-30T19:32:36+09:00
Draft is in docs/notes.md

-- human, 2026-11-30T19:32:36+09:00
- target: v1.2
- due: Friday

-- human, 2026-11-30T19:32:36+09:00
published
```

(The first two comments were added with [comment](#comment) before the item was finished.)

With several numbers, the same note goes on each item, and the items are changed one by one (each in its own
write; a number given twice counts once). The number of each closed item is printed. One that fails (not found,
refused by policy) is reported on stderr and does not stop the others; the last line names the numbers that were
not closed, and the exit code is that of the first failure. A word that is not an item number stops the command
before anything is written.

```console
$ atask done 3 99 4 -m "merged"
3
atask: atask-99: item atask-99 not found
  hint: list items with: atask ls --all
atask: not closed: atask-99 (1 of 3)
4
```

[`cancel`](#cancel) takes several numbers in the same way.

## cancel

Closes items as not done: the status becomes `cancelled`. The reason is required and is kept as a comment.

```
atask cancel <n>... -m <reason>
```

| Flag | Meaning |
|------|---------|
| `-m`, `--note <text>` | Why. Required |

An item that is already `cancelled` is left alone (nothing is written). A `done` item becomes `cancelled`.

```console
$ atask cancel 2
atask: cancel needs a reason
  hint: say why: atask cancel 2 -m "<reason>"
$ atask cancel 2 -m "not needed"
2
```

## reopen

Makes a `done` or `cancelled` item `open` again and clears its closing time. It takes no flags. An item that is
not finished is left alone (nothing is written, exit code 0). The comments stay.

```
atask reopen <n>
```

```console
$ atask reopen 2
2
```

To put a finished item straight into another status, use `atask edit <n> -s waiting` (it needs the `reopen`
permission as well).

## comment

Adds a comment to an item: an answer, a progress note. The comment records the acting role and the time, and
the item's update time moves. Finished items can be commented on. Comments cannot be changed or removed.

```
atask comment <n> <text>
atask comment <n> --body-file <path|->
```

| Flag | Meaning |
|------|---------|
| `--body-file <path\|->` | Read the comment from a file, or from stdin with `-` (instead of `<text>`) |

```console
$ atask comment 1 "Draft is in docs/notes.md"
1
$ printf '%s\n' "- target: v1.2
- due: Friday" | atask comment 1 --body-file -
1
$ atask comment 1 ''
atask: comment must not be empty
  hint: give the text: atask comment <n> "<text>" or --body-file <path|->
```

The number printed is the item's.

## report

Shows, adds to or replaces an item's report: what was done and what was found (pull requests, releases, runs,
findings), written so that it can go outside as it is, for example as the background of a GitHub pull request
or issue. The description says what to do, the comments are the conversation, the report is the outcome. See
[items](items.md#report).

```
atask report <n>                                     # show it (nothing when it is empty)
atask report <n> <text> | --body-file <path|->       # add to its end
atask report <n> --replace <text> | --body-file …    # put the text in its place ("" clears it)
```

| Flag | Meaning |
|------|---------|
| `--body-file <path\|->` | Read the text from a file, or from stdin with `-` (instead of `<text>`) |
| `--replace` | Put the text in place of the report instead of adding to its end; an empty text clears it |

Added text goes after the report with one empty line between, so several sessions and people can add to the
same report without overwriting each other. The item's update time moves; closed items take reports too.

```console
$ atask report 1 "Added the form.
- PR: https://github.com/example/web/pull/19"
1
$ echo "Found: the session lasts 30 days." | atask report 1 --body-file -
1
$ atask report 1
Added the form.
- PR: https://github.com/example/web/pull/19

Found: the session lasts 30 days.
```

Before writing, the whole report is checked with the rules of the agent plugin's outbound guard; text that
carries local work information is refused (exit code 1) and nothing is written:

- atask item numbers (`atask-12`, `atask #12`);
- `#` followed by a number, of any length: a report has no target repository, so write a GitHub issue or pull
  request as its URL;
- the item's thread and the writer's thread (composite names such as `web__login`);
- the report labels in brackets (`[done]`, the `[post]` names);
- the words and patterns of [`[outbound]`](configuration.md#outbound), and the words of its `always_words_file` (the message names the line of the file, not the word).

```console
$ atask report 1 "PR #19 merged"
atask: the report of item atask-1 would carry local work information, so it could not go outside as it is; nothing was written. Rewrite it and run again (do not work around this check):
- #number: "#19" -> write a GitHub issue or pull request as its URL (https://github.com/<owner>/<repo>/pull/<n>); remove atask item numbers
  hint: keep what only this workspace knows in a comment (atask comment) or the description
```

When only the report that is already there is refused (the `[outbound]` words changed after it was written),
the hint says to rewrite it with `--replace`. `--format json` of `atask report <n>` prints `id`, `title` and
`report`; `--format tsv` prints the number and the report on one line.

The [policy](roles.md) operation is `report`. A guarded role may add to the report of an item with a guard
label, but not `--replace` it (exit code 4).

## post

What a working session uses to write to whoever coordinates the work. It is a short form of `add`: it creates
an item in the **current thread** with the status and the assignee of a preset, and labels it with the preset's
name.

```
atask post <name> <title> [-b <text>|--body-file <path|->] [--thread <name>] [--reply-to <n>]
```

| Flag | Meaning |
|------|---------|
| `<name>` | A preset of `[post]` in the config. The built-in ones: `start`, `decision` (filed as `done`), `question`, `request`, `blocker` (`waiting`), `done` (`review`) |
| `<title>` | One line |
| `-b`, `--body <text>` / `--body-file <path\|->` | The description |
| `--thread <name>` | The thread to post to, instead of the current one |
| `--reply-to <n>` | The number of an item this one continues. `→ atask-<n>` is added as the last line of the description. The item must exist (exit code 2 otherwise). |

The thread is decided in this order: `--thread`, the environment variable named by `[thread] env` (default
`ATASK_THREAD`), then the first `[[thread.rules]]` entry that matches the working directory. When none gives a
name, `post` fails with exit code 1. Priority and extra labels cannot be given; add them afterwards with `edit`.

The examples below use a config in which the presets that wait are assigned to `lead`
([working in several sessions](workflow.md) has the whole file).

```console
$ export ATASK_THREAD=web__login
$ ATASK_ROLE=worker atask post start "Login form"
7
$ printf '%s\n' "1. Include password reset? → suggested: no (there is no mail service yet)" | ATASK_ROLE=worker atask post question "Password reset in the first version?" --body-file -
8
$ atask show 8
atask-8 [waiting] Password reset in the first version?
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:32:38+09:00
updated:  2026-11-30T19:32:38+09:00

1. Include password reset? → suggested: no (there is no mail service yet)
$ ATASK_ROLE=worker atask post question "Handle reset in the next version?" --reply-to 8
10
$ atask show 10
atask-10 [waiting] Handle reset in the next version?
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:32:39+09:00
updated:  2026-11-30T19:32:39+09:00

→ atask-8
```

```console
$ ATASK_ROLE=worker atask post note x
atask: unknown post name "note"
  hint: known names: start, decision, question, request, blocker, done ([post] in config.toml)
$ atask post start x          # in ~/work, without ATASK_THREAD
atask: cannot tell which thread to use in ~/work
  hint: pass --thread <name>, set ATASK_THREAD, or add a [[thread.rules]] entry to config.toml that matches this directory
```

## keep-open

Says that the session of the current thread should stay open (a dev server is running, say), or takes that
back. A session manager reads it with [keep](#keep) before it closes a session.

```
atask keep-open <reason> [--thread <name>]
atask keep-open --off [--thread <name>]
```

| Flag | Meaning |
|------|---------|
| `<reason>` | Why; one line, not empty |
| `--off` | Take it back |
| `--thread <name>` | The thread, instead of the current one (decided as for `post`) |

The mark is an ordinary item: `open`, labelled `keep`, in that thread, with the reason as its title. Saying it
again with another reason retitles the same item. `--off` sets the thread's keep items to `done` and prints
their numbers; when there is none it prints nothing and succeeds.

```console
$ ATASK_ROLE=worker atask keep-open "dev server (npm run dev) is running"
11
$ atask keep web__login
dev server (npm run dev) is running
$ atask ls --thread web__login
atask-11      dev server (npm run dev) is running +keep
$ ATASK_ROLE=worker atask keep-open --off
11
$ ATASK_ROLE=worker atask keep-open --off
$ atask keep web__login
```

With `--format json` it prints `{"ids": [11], "keep_open": "<reason>", "thread": "web__login"}`
(`"ids": []` and `"keep_open": null` for an `--off` that found nothing).

## web

Serves the items to a browser on this machine and opens it. With `--lan`, phones on the same Wi-Fi can open it
too. Stop it with Ctrl-C.

```
atask web [--port <n>] [--no-open] [--interval <duration>] [--lan] [--lan-ip <address>]
```

| Flag | Meaning |
|------|---------|
| `--port <n>` | The port on 127.0.0.1 (default 7362; the LAN address uses the same one). `0` picks a free one |
| `--no-open` | Do not open the browser; only print the address |
| `--interval <duration>` | How often the page asks whether the database changed (default `2s`, at least `100ms`) |
| `--lan` | Also listen on this machine's address on the local network, and print a URL for phones (with a password of this run in it) and its QR code. See [On a phone (`--lan`)](#on-a-phone---lan) |
| `--lan-ip <address>` | The address `--lan` listens on, when the one it picks is not the right one (implies `--lan`) |

```console
$ atask web
atask web: http://127.0.0.1:7362/ (acting as "human"; Ctrl-C stops it)
```

The page has five views, **Now**, **Map**, **Timeline**, **Items** and **Labels** (the tabs: at the bottom on a phone,
on the left on a wide screen), and one item beside them. It opens on Now when [`[assignees]`](configuration.md#assignees)
has a person (`kind = "person"`), else on Items; `#view=now`, `#view=map`, `#view=timeline`, `#view=items` and
`#view=labels` in the address choose one. Older addresses
still work: `#view=board` opens Now, `#view=list` opens Items, and an address with only filters, such as a
bookmark of `#assignee=user`, opens Items with them. On a phone the item takes the whole screen, and Back returns
to the list where it was.

- **Now**: what to look at first. The numbers at the top jump to their sections.
  - **Your turn** (or **Waiting for people** when there are several people): the items a person has to do or to
    answer, by person, yours first. **Answer** (or **Open**) opens the item with the cursor in the answer box. A
    person with more than 20 shows "N more", which opens Items filtered to them.
  - **Waiting for an answer or a check**: the waiting and review items of agents and of nobody (12, then "N
    more" in Items).
  - **Agents at work**: one card per thread with something unfinished: its name, whose turn it is and for how
    long, the item at work, and a square per report so far (yellow: waiting for a person). The card opens the
    thread in Timeline; past 8 threads, "N more" opens the list of threads.
  - **The rest**: the open items each agent has, the open items nobody has, and the parked ones, as counts that
    open Items filtered to them.
  - **Latest**: the last six things that happened today (as in Days, below), and **Open the timeline**.
- **Map**: all the work on one screen, then as a board of columns. It only shows; a card opens the item, where the
  writes are. In English or Japanese (the browser's language, or the button at the top; the browser remembers it).
  - **The map**: how many items are moving, unfinished, and finished in the last 7 days (with a bar per day); the
    people and how many items wait for them; a card for each fixed agent name, for each shape of
    [`[assignees]`](configuration.md#assignees) (all its sessions together), for the items nobody has and for the
    parked ones; and a card for each label of a label group (without groups, for each label in use), the 9 with
    the most first. A card opens its board; **All items** opens the board of everything, and the search box the
    board of what it finds (number, title, assignee, thread, labels).
  - **The board**: one column per state, on a phone one at a time. **Not started**: parked, or open with nobody.
    **With the coordinator**: open items of a [coordinator](configuration.md#assignees). **In progress**: open
    items of the other agents. **Waiting for an answer**: waiting and review items of agents and of nobody.
    **Waiting for people**: what a person has to do or answer. **Finished**: done in the last 7 days; reports
    filed as done or waiting (by [`post`](#post)) are left out. A column shows 40, then "Show more".
  - **A card** says since when it is in its state (its last change), and the kind of report it is. In progress, it
    has the last report of its thread, and **Moving** when something changed in the thread within the last hour,
    it is not blocked and no report of the thread waits for an answer; else who the thread waits for, or how long it has
    been quiet. An item with [parts](items.md#parts-and-blockers) has "1 of 4 done"; one with unfinished
    blockers is marked **Blocked by**. The due date (red when it has passed) and the names of the links are there too.
  - `#view=map&all=1`, `#view=map&label=web` and `#view=map&q=login` open a board.
- **Timeline**: what happened, read two ways.
  - **Threads**: the threads with something unfinished or updated today, as the cards of Now, with a box to
    filter them by name. A thread opens as one line from top to bottom: each item when it was made (its kind,
    status, assignee, title and the start of its description), each comment (who wrote it, and "closed with" for
    the note of `atask done -m`), each item closed without a note, a line for each day, and the gaps of ten
    minutes or more between them. A gap during which an item waited for an answer or a check says **waiting for
    \<name\>** (yellow when it is a person); the name is the item's assignee now, since atask does not record when
    the assignee changed. The last line is the thread now. A title opens the item; the thread link of an item
    opens its thread here too (`#view=timeline&tl=threads&thread=web__login`).
  - **Days**: what happened each day, newest first: new items, comments and closings, with the counts of the
    day. The chips keep one kind of report (the [`post`](#post) names that day has) or **Items** (the items
    that are not reports). **Earlier** adds the last day before with anything. `#view=timeline&tl=days&day=2026-12-21`
    starts at a given day.
- **Items**: filter by text in the title or description, and under **Filters** by status (unfinished by
  default; `closed` and `all` show finished items too; the parked statuses of config.toml and the statuses that
  config.toml no longer lists are there too), assignee, label and thread, or tick **Include put aside** to add the
  parked ones. Each filter shows as a chip that removes it, and the same list as an `atask ls` command under
  them. Group by status, by who has them, or by the labels of a label group of `[labels]`, as sections that fold
  or as columns side by side (columns by default on a wide screen). Items in a group are in the order of whose
  turn: waiting, review, open, then parked; then by priority and the newest first. A group shows 50 and "Show N
  more". It asks for up to 2,000 items; narrow the filters for the rest. **Finished, updated today**, at the
  bottom, lists what was closed and updated today (reports only with **Show reports**). The view, the filters
  and the open item are kept in the address (`#view=items&status=all&item=12`), so a reload or a bookmark keeps
  them. **Help** explains the views, the statuses and the labels of `[labels]` by group (with who puts them on),
  the labels atask uses and the refused ones.
- **Labels**: the unfinished items counted by label and status, in one table. The rows are the labels of one
  label group of [`[labels]`](configuration.md#labels) (with several groups, a switch above the table picks one;
  without any group, the rows are the labels in use, except the ones atask itself uses: the [`post`](#post)
  names, the guard labels, `keep`, and the refused ones). The columns are waiting, review, open, the parked
  statuses of config.toml, and **closed today** (done or cancelled today). A number opens those items in Items
  (for example `#view=items&label=web&status=waiting`); a dot is zero. The yellow number beside a label is how
  many of its items wait for a person. An item with two labels of the group counts in both rows, and once in the
  last row (**all**); the row above it counts the items with no label of the group. Labels with nothing
  unfinished (only items closed today) fold into **N labels with nothing unfinished**. Rows with the most for
  people come first, then those with the most unfinished. On a narrow screen only the table scrolls sideways,
  and the label stays in view. `#view=labels&group=repo` opens a given group.
- **One item**: whose turn it is and for how long, the labels, the thread (a link to it in Timeline), the due date
  (red when it has passed), the links, the
  description, the [report](#report) (links open in a new tab; **Copy** puts the whole report on the clipboard,
  and over the plain http of `--lan`, where the browser has no clipboard for the page, selects it so that the
  system's menu can copy it) and the comments. Under them, the answer box: **Comment** (as `atask comment`;
  ⌘/Ctrl + Enter) and **Done** (as `atask done -m` with the text as the note; it reads **Answer and close** on a
  waiting item). Your draft is kept per item while you browse or the view updates automatically. Reloading the
  browser tab clears drafts. **More**
  has the other writes: **status** (as `atask edit -s`), **priority** (as `atask edit -p`; 0 removes it),
  **labels** (put on and take off, as `atask edit -l` and `--unlabel`; the labels that may be put on are offered
  as you type) and **add to the report** (as `atask report <n> <text>`; a refusal shows why and keeps the text).
  Nothing else is written from the page: adding, retitling, editing the description, replacing the report,
  assignee, due date, links and cancel stay with the commands.
- The page reloads by itself when the database changes (another session wrote, say).

Writes go through the same code as the commands, as the role atask web was started with (`acting as` in the
header): the [policy](roles.md) and the guard labels apply the same way, the daily backup is made, and a
refused write shows the same message and hint on the page.

The due date and the links are in the JSON the page reads (`GET /api/items`, `/api/items/<n>`, `/api/board`,
`/api/map`); the page shows them on the item and on the cards of Map. `GET /api/items` takes `due_by=<yyyy-MM-dd>` and `sort=due`, as
`atask ls --due-by` and `--sort due`. Two writes, guarded like the others (below), set them:

| `POST` | Body | As |
|--------|------|----|
| `/api/items/<n>/due` | `{"due": "2027-01-15"}` (`""` takes it off) | `atask edit --due` |
| `/api/items/<n>/links` | `{"add": [{"url": "https://…", "name": "PR 19"}], "remove": ["https://…"]}` (either one may be left out, and `name` too) | `atask edit --link`, `--unlink` |

It listens on 127.0.0.1 only (unless `--lan`, below); other machines cannot reach it. Against other sites in the
same browser:

- every request must name this server in its `Host` header (`127.0.0.1:<port>` or `localhost:<port>`), so a
  site that points its own name at 127.0.0.1 (DNS rebinding) gets an error;
- a write must be a `POST` with a JSON body, carry the token of this run (a random value in the page, sent in
  the `X-Atask-Token` header; it changes every time atask web starts), and pass Go's cross-origin check
  (`Sec-Fetch-Site` / `Origin`). There are no CORS headers, so other sites can neither read the answers nor
  send the token;
- the page sets a strict Content-Security-Policy (its own scripts only, Trusted Types, no framing) and puts
  text from the database in the page only as text.

When the port is taken (atask web is already running, most often), it says so and exits with 1.

### On a phone (`--lan`)

```console
$ atask web --lan
atask web: http://127.0.0.1:7362/ (acting as "human"; Ctrl-C stops it)
atask web: on the network: http://192.168.1.23:7362/?t=AbCdEfGhIjKlMnOpQrStUv (open it on a phone on the same Wi-Fi, or scan the code)
  (a QR code of that URL)
atask: warning: anyone on the same Wi-Fi who knows this URL can read and change the items (as this role)
```

Open the second URL on the phone (or point its camera at the QR code). The page is the same, with the same
writes, laid out for a narrow screen: the list as cards, and one item at a time with **← Back** to return to the list.

- Without `--lan` nothing changes: atask web listens on 127.0.0.1 only.
- With it, atask web listens on one more address: an IPv4 address of a network interface that is up, not
  loopback, not a point-to-point link (most VPNs) and not link-local (169.254.x.x), private ones (192.168.x.x,
  10.x.x.x, 172.16–31.x.x) first. It does not listen on 0.0.0.0. When the machine has several, it says which it
  took; pick another with `--lan-ip`. With none (no network), it exits with 1.
- `t=` is the password of this run: 128 random bits, new every time atask web starts. A request to the network
  address without it, or with a wrong one, gets an empty 404, as does one whose `Host` is not that address. The
  first page puts the password in a cookie (`HttpOnly`, `SameSite=Strict`, gone when the browser closes) and takes
  `t=` out of the address bar; the page and its requests go on with the cookie. To open it again after closing
  the browser, use the URL with `t=` again.
- Past the password it is the same server: a write needs the write token from the page and must pass the
  cross-origin check (over plain HTTP the phone sends no `Sec-Fetch-Site`, so the check compares `Origin` with
  `Host`), with no CORS headers and the same Content-Security-Policy.
- It is plain HTTP: the network can see the URL and the items. Use it on a network you trust, such as your home
  Wi-Fi, and stop atask web when you are done.

## init

Creates a workspace: the directory `.atask/` with the database (`atask.db`) and a `config.toml` in which every
line is a comment (so the defaults apply). Prints the directory.

```
atask init [dir]
```

`dir` defaults to the current directory. Running it again changes nothing: an existing `config.toml` and
database are kept.

```console
$ atask init
/home/you/work/.atask
$ ls -a .atask
.
..
atask.db
config.toml
```

`init` is not required: any command that writes creates the database it was pointed at
(see [where the data lives](configuration.md#where-the-data-lives)). It is what makes atask find the workspace
from the directories below it.

## config show

Shows which workspace is in use, how it was found, the acting role, the current thread, and the effective
config (the file merged over the defaults, written as TOML). It reads no database, so it works before `init`
and with a database of schema version 1 to 4.

```
atask config show
```

```console
$ atask config show
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      human
thread:    (none)

[identity]
role_env = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"

[post]
start = { status = "done" }
decision = { status = "done" }
question = { status = "waiting" }
request = { status = "waiting" }
blocker = { status = "waiting" }
done = { status = "review" }

[status.open]
desc = "To do: the assignee moves it forward."

[status.waiting]
desc = "Waiting for an answer: the assignee is the one to answer."

[status.review]
desc = "Finished work waiting for a check."

[status.done]
desc = "Finished."

[status.cancelled]
desc = "Closed without being done (the reason is a comment)."
```

`found by` is `flag` (`--db`), `env` (`ATASK_DB`), `search` (`.atask/` in the current directory or a parent) or
`xdg`. When the config file does not exist, the `config:` line ends with `(not found; using defaults)`.
`--format tsv` prints `key<TAB>value` lines (`workspace`, `database`, `config_file`, `config_exists`,
`found_by`, `role`, `thread`) with full paths; `--format json` adds the whole config under `config`.

## statuses

Lists the statuses: every status of the config (the five built-in ones, then those added in `[status]` of
config.toml), with its kind, its description and the number of items that have it, then every status items have
that the config no longer lists (kind `not in config`, no description). It only reads.

```
atask statuses
```

```console
$ atask statuses
STATUS     KIND           ITEMS  DESCRIPTION
open       built-in           2  To do: the assignee moves it forward.
waiting    built-in           0  Waiting for an answer: the assignee is the one to answer.
review     built-in           0  Finished work waiting for a check.
done       built-in           0  Finished.
cancelled  built-in           0  Closed without being done (the reason is a comment).
backlog    parked             1  Not now; moved back with atask edit <n> -s open
blocked    not in config      1
```

`--format tsv` prints `name<TAB>kind<TAB>items<TAB>description` lines without the heading, and `--format json`
an array of `{"name", "kind", "desc", "items"}`. What the kinds mean: [items](items.md#status).

## labels

Lists the labels, registers names in a group of `[labels]`, and tidies the labels of the items. What may be put on
an item is in [items](items.md#allowed-labels-and-what-they-are-for), the settings in
[configuration](configuration.md#labels).

```
atask labels
atask labels add <group> <name> -d '<what it is for>'
atask labels rm <name>
atask labels merge <from> <to> [--apply]
atask labels --prune [--apply]
```

| Flag | Meaning |
|------|---------|
| `-d`, `--desc` | `add`: what the label is for (one line; required) |
| `--apply` | `merge` and `--prune`: change the items (without it they only print what would change) |
| `--prune` | the labels the config does not allow and the items they would be taken off |

**`atask labels`** lists every label of the config (`[labels.names]`, the registered names, the `[post]` names,
the guard labels, `keep`, `[labels.deny]`) and every label on an item, also those no item has: the kind, the
description and who puts it on, the number of unfinished items (not done or cancelled; parked ones count) and of all items with it, and the day one of them
last changed. They are in the order of the kinds below, then the most used first. Anyone may run it. The outputs in this section are from the test transcript `internal/cli/testdata/labels.golden` (some rows left out).

| Kind | Meaning |
|------|---------|
| `names` | in `[labels.names]` |
| `group:<group>` | registered in that group with `atask labels add` |
| `post`, `guard`, `keep` | a label atask gives a meaning to; always allowed |
| `any` | no `[labels]` in config.toml: any label may be used |
| `deny` | in `[labels.deny]`: refused (the description column shows the hint) |
| `not allowed` | not in `[labels]` (or registered in a group the config no longer has): refused |

```console
$ atask labels
LABEL         KIND           OPEN    ALL  LAST        DESCRIPTION
kaizen        names             1      1  2026-01-02  a note on how the work is done (by manager)
seen          names             0      0  -           a decision the manager has read (by manager)
atask         group:repo        2      2  2026-01-02  atask (kmk2t/atask) (by manager, designer)
label-status  group:series      0      0  -           labels and statuses (docs/label-status.md) (by designer)
question      post              1      1  2026-01-02  an item made by atask post question
feature       guard             1      1  2026-01-02  a request from the user (by manager)
keep          keep              1      1  2026-01-02  atask keep-open: the thread's session should stay open
backlog       deny              0      1  2026-01-02  refused: backlog is a status: atask edit <n> -s backlog
heritage      not allowed       0      2  2026-01-02  not in [labels]
```

`--format tsv` prints `name<TAB>kind<TAB>open<TAB>all<TAB>last_used<TAB>desc<TAB>by<TAB>hint` lines without the
heading (`kind` as `group:<group>`), and `--format json` an array of `{"name", "kind", "group", "desc", "by",
"hint", "open", "all", "last_used"}`.

**`atask labels add <group> <name> -d '<desc>'`** registers a name in a group of `[[labels.groups]]`, with what it
is for. Only the roles in the group's `register` may (exit code 4 otherwise; the hint is the role's `ask`, or the
roles that may). `-d` is required. The name must not be in `[labels.names]` or `[labels.deny]`, be a label atask
uses, or be registered in another group (exit code 1). Running it again for the same group changes the
description.

```console
$ atask labels add series label-status -d 'labels and statuses (docs/label-status.md)'
label label-status registered in the group series: labels and statuses (docs/label-status.md)
```

**`atask labels rm <name>`** takes a registered name back (same roles). When an item still has the label it is
exit code 3; the hint says how to find those items (`atask ls -l <name> --all`) and take the label off or merge
it.

**`atask labels merge <from> <to>`** puts `<to>` on every item with `<from>` and takes `<from>` off (two
spellings of one thing). `<to>` must be a label that may be put on (exit code 1 otherwise). Without `--apply` it
prints how many items have `<from>`; with it, it changes the items in one transaction and keeps their
`updated_at` (tidying labels does not move an item up the list). No copy of the database is made first; take one
with [backup](#backup) when you want it.

```console
$ atask labels merge game atask
merge game into atask: 1 item(s) have game (0 of them have atask too); updated_at is kept
nothing was written; to merge: atask labels merge game atask --apply
$ atask labels merge game atask --apply
merged game into atask on 1 item(s) (0 of them had atask already); updated_at is kept
```

**`atask labels --prune`** lists the labels on items that the config does not allow (kinds `deny` and `not
allowed`) and how many items they would be taken off. With `--apply` it takes them off every item in one
transaction, keeping `updated_at` (no copy is made first, as with `merge`). Without `[labels]` there is nothing to take
off.

```console
$ atask labels --prune
labels to take off (not allowed by config.toml):
LABEL     KIND          OPEN    ALL  LAST        WHY
backlog   deny             0      1  2026-01-02  refused: backlog is a status: atask edit <n> -s backlog
ready     deny             1      1  2026-01-02  refused: ready is gone: leave it open
heritage  not allowed      0      2  2026-01-02  not in [labels]
would take 4 label(s) off 3 item(s); updated_at is kept
nothing was written; to take them off: atask labels --prune --apply
```

`--format json` prints `{"applied", "items", "labels"}`, where `labels` are the rows of the list with
`removed` (the items the label is taken off); `merge` prints `{"applied", "from", "to", "items", "added"}`.

`merge --apply` and `--prune --apply` change many items, so they need `edit` and are refused (exit code 4) to a
role whose `deny` has `edit` and to a `guarded` role (it may not touch the items with a guard label). Listing and
the runs without `--apply` are open to every role.

## assignees

Lists the assignee names of [`[assignees]`](configuration.md#assignees) with how many items each has, and gives
the items of one name (or of every name with one prefix) another name.

```
atask assignees
atask assignees rename <from> <to> [--apply]
```

| Flag | Meaning |
|------|---------|
| `--apply` | `rename`: change the items (without it, it only prints what would change) |

**`atask assignees`** lists the fixed names, then the shapes, each with its kind (`person` or `agent`), the number
of unfinished items (not done or cancelled; parked ones count) and what it is for; a shape counts the items whose
assignee has it. Then the unfinished items nobody has, the names in use that `[assignees]` does not allow (with
the number of all their items when some are finished) and `how_to_add`. Without `[assignees]` it lists the names
in use and says that any name may be used. Anyone may run it. The outputs in this section are from the test
transcript `internal/cli/testdata/assignees.golden`.

```console
$ atask assignees
NAME                    KIND    ITEMS  DESC
user                    person      0  The human: does it (open) or answers it (waiting, review)
manager                 agent       0  The coordinator
worker:{repo}/{task}    agent       0  A worker session that has the item in hand
(nobody)                            1
Not allowed by [assignees] (in use):
  session:atask/x                   1  (2 in all)
  session:web/login                 1
To give their items an allowed name: atask assignees rename <from> <to>
To add a name: ask the manager to add it to [assignees] in config.toml
```

`--format tsv` prints `what<TAB>name<TAB>kind<TAB>items<TAB>all<TAB>desc` lines without the heading (`what` is
`name`, `shape`, `nobody` or `not-allowed`), and `--format json`
`{"listed", "how_to_add", "names", "shapes", "nobody", "not_allowed"}` (each row with `items` and `all`).

**`atask assignees rename <from> <to>`** gives every item assigned to `<from>`, finished ones too, the assignee
`<to>`. A `*` at the end of both renames by prefix: `atask assignees rename 'session:*' 'worker:*'` turns
`session:atask/x` into `worker:atask/x`. Only a trailing `*` is special. Without `--apply` it prints what would
change; with it, it changes the items in one transaction, keeps their `updated_at` and writes no comment. No copy
of the database is made first; take one with [backup](#backup) when you want it.

```console
$ atask assignees rename 'session:*' 'worker:*'
would rename (finished items too; updated_at is kept):
  session:atask/x → worker:atask/x      1 (0 unfinished)
  session:web/login → worker:web/login  1 (1 unfinished)
  total                                 2 (1 unfinished)
nothing was written; to rename: atask assignees rename 'session:*' 'worker:*' --apply
```

It is a usage error (exit code 1, nothing written) when only one of the two ends with `*`, when they are the
same, when `<to>` is empty (clear one item's assignee with `atask edit <n> -a ""`), or when `[assignees]` does
not allow a new name (the error lists them). When no item matches it says so and exits with 0. `--format json`
prints `{"applied", "from", "to", "names", "items", "open"}` (`names`: one `{"from", "to", "items", "open"}` per
assignee that changes), `--format tsv` one `from<TAB>to<TAB>items<TAB>open<TAB>applied` line per assignee.

`rename --apply` needs what `labels merge --apply` needs: it is refused (exit code 4) to a role whose `deny` has
`edit` and to a `guarded` role.

## backup

Copies the database to `<workspace>/backups/atask-<yyyyMMdd-HHmmss>.db` and prints the file (`{"file": "…"}`
with `--format json`). A copy made this way is never removed or overwritten; a second copy in the same second
gets `-2` in its name.

```
atask backup
```

```console
$ atask backup
/home/you/work/.atask/backups/atask-20261130-193237.db
```

atask also copies the database by itself before the first write of each day
(`backups/atask-<yyyyMMdd>.db`, the newest 14 kept); see [configuration](configuration.md#backups).

## migrate

Moves an older database to the current format (schema version 8): one written by atask from before December 2026 (separate todos,
inbox entries and tickets; schema versions 1 to 4) to items and comments, or one of schema version 5 (before
`[status]`), 6 (before the [report](#report)) or 7 (before [links](items.md#links) and [due dates](items.md#due-date)). Without `--apply` it only reads and prints what would happen.
Afterwards an older atask cannot open the database.

```
atask migrate [--apply]
```

| Flag | Meaning |
|------|---------|
| `--apply` | Move it (in one transaction). No copy is made first; take one with [backup](#backup) when you want it |

With a database that is already current there is nothing to do:

```console
$ atask migrate
nothing to migrate: the database is already in the current format
```

With a database of schema version 5, 6 or 7, items are built again and the rows copied; numbers, indexes and
comments stay as they are. From version 5 (the output is from the tests,
`internal/cli/testdata/migrate-v5.golden`) the fixed list of five statuses goes, so the statuses of `[status]`
can be written, and the table of registered labels is created; from version 5 or 6 the empty report column is
added, and from all three the empty columns for the due date and the links. One `--apply` goes all the way.

```console
$ atask ls
atask: the database is in an older format (schema version 5; this atask uses 8); nothing was changed
  hint: run `atask migrate` to see what would be moved, then `atask migrate --apply`
$ atask migrate
schema version 5: what moving the database to version 8 would change
  items          4  kept with their numbers: open 1, waiting 1, review 0, done 1, cancelled 1
  comments       3  kept
  - items.status: the check for the five built-in statuses is lifted, so the statuses of [status] in config.toml can be written
  - label_names: created, empty (labels registered with a description)
  - items.report: added, empty on every item (what was done, written with atask report)
  - items.due and items.links: added, empty on every item (a due date and web links, written with atask add / edit)
afterwards an atask that uses version 5 cannot open the database
nothing was written; to move the data: atask migrate --apply
$ atask migrate --apply
schema version 5: what moving the database to version 8 changed
  …
migrated: the database is now schema version 8 (an atask that uses version 5 cannot open it)
```

From version 6 only the last two changes are listed, from version 7 only the last. With a database of schema version 4 (this output is from the tests,
`internal/cli/testdata/migrate.golden`; such a database goes straight to version 8):

```console
$ atask migrate
Old database (schema version 4): what would become items and comments
  todos          6  numbers kept
  entries        8  numbers + 1000
  tickets        5  numbers 1009–1013
  keep-open      1  number 1014
  items         20  open 5, waiting 3, review 2, done 7, cancelled 3
  comments       5  from closing notes
open entries that would get no assignee: 3 ([post] names nobody for them)
  (to say whose turn they are, write [post] with assignee = "<who>" in config.toml before --apply,
   or use atask edit <n> -a <who> afterwards)
awaiting, counts, open-count and keep answer as before for every thread
nothing was written; to move the data: atask migrate --apply
```

What moves where:

- Todos keep their numbers.
- Inbox entries get their number plus 1000 (or the next multiple of 1000 above the highest todo) and their kind
  as a label. An entry that is still open gets its assignee from the `[post]` preset of its kind in the config
  at that moment.
- Tickets become items labelled with their series, numbered after the entries.
- A keep-open mark becomes an open item labelled `keep`.
- Closing notes become comments. The columns that are gone (waiting, next, place, refs, a ticket's file,
  blockers and unmet gates) become lines at the end of the description.
- `migrate` names the threads for which `awaiting`, `counts`, `open-count` or `keep` would answer differently
  afterwards (a waiting todo or a ticket in review that shares a thread with a session counts as an item of
  that thread now).

Until it is moved, an older database is left untouched: every command that reads or writes the database, except
`migrate`, stops with exit code 3 (`help`, `version` and `config show` work). To go back, restore a copy from
`backups/` (the daily one, or one made with `atask backup` before moving) and the older binary. `--format tsv` and `--format json` print the same numbers as
`key<TAB>value` lines and as one object.

## awaiting

For session managers. Tells whether a thread waits for someone: it prints the name when the thread's newest
item (the one with the highest number, keep-open items aside) is `waiting` or `review`, and nothing otherwise.
The name is the item's preset label (`question`, `request`, `blocker`, `done` …), or its status when it has
none. The assignee does not matter.

```
atask awaiting <thread>
```

```console
$ atask awaiting web__login
question
$ atask awaiting web__login --format tsv
question	8
$ atask awaiting web__login --format json
{
  "id": 8,
  "kind": "question",
  "thread": "web__login"
}
$ atask done 8 -m "No. Leave it out."
8
$ atask awaiting web__login
$ atask awaiting no__such --format json
{
  "id": null,
  "kind": null,
  "thread": "no__such"
}
```

The default `text` output is the name alone; the number comes with `--format tsv` (`name<TAB>number`) and
`json`. A thread that does not exist answers "nothing" with exit code 0.

## counts

For session managers. Prints, for every thread that has an item, `thread<TAB>count`: the number of its items
that carry the label of a preset that waits (a `[post]` preset whose status is `waiting` or `review`), whatever
their status is now. Answering an item does not lower the count, so a count that grew means something new was
posted. Threads without such an item are listed with `0`; the lines are ordered by thread name.

```
atask counts
```

```console
$ atask counts
web__login	1
web__readme	0
$ atask counts --format json
[
  {
    "thread": "web__login",
    "count": 1
  },
  {
    "thread": "web__readme",
    "count": 0
  }
]
```

`text` and `tsv` are the same here. The label is what counts, not how the item was made: an item added with
`atask add -l question --thread …` is counted too.

## open-count

For session managers. Prints the number of `waiting` and `review` items of a thread (`open` items are not
counted), or `-` when the thread has no items at all.

```
atask open-count <thread>
```

```console
$ atask open-count web__login
1
$ atask open-count no__such
-
$ atask open-count web__login --format json
{
  "open": 1,
  "thread": "web__login"
}
```

In json, `"open"` is `null` for a thread without items.

## keep

For session managers. Prints the keep-open reason of a thread, or nothing when it is not set (see
[keep-open](#keep-open)).

```
atask keep <thread>
```

```console
$ atask keep web__login
dev server (npm run dev) is running
$ atask keep web__login --format json
{
  "keep_open": "dev server (npm run dev) is running",
  "thread": "web__login"
}
```

In json, `"keep_open"` is `null` when it is not set.

## version

```console
$ atask version
atask 24e0a7b
```

The version is set when the binary is built (`make build`, `make install`); `go install …@v0.0.1` prints the
tag (`atask v0.0.1`), and a plain `go build` prints `atask dev`.

## help

`atask help`, or `atask` without arguments, prints every command with its usage line and summary, the
statuses, the global flags and the exit codes:

```console
$ atask help
atask — a small task list for agents and humans, backed by SQLite

Everyday:
  atask add <title> [-b <text>|--body-file <path|->] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]']
      add an item; prints its number
  atask ls [-s <status,…>] [-a <who>|--who people|agents|nobody] [-l a,b] [--thread <name>|--mine] [--all|--closed] [--since <day>] [--grep <text>] [--due-by <day>] [--sort due]
      list unfinished items: by priority, then the most recently updated (one thread: by number); --who: only items assigned to a person ([assignees] kind = "person"), to anyone else, or to nobody; --due-by: only items due on or before the day (or today)
  atask board [-l a,b] [--all]
      the unfinished items by whose turn they are: waiting for people (a person's items), waiting for an answer or a check (waiting or review with an agent or nobody), in progress (open with an agent); open items nobody has and parked ones are counted (--all lists the open items nobody has)
  atask show <n>
      show one item with its description and comments
  atask edit <n> [--title …] [-b …|--body-file …] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--unlabel a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]'] [--unlink <url>]
      change one item (-l adds labels, -a "" clears the assignee, -p 0 removes the priority, --due "" the due date; --link adds a link, --unlink removes one)
  atask done <n>... [-m <note>]
      finish items; the note is kept as a comment on each (already done: nothing is written; cancelled: becomes done); of several, one that fails does not stop the others
  atask cancel <n>... -m <reason>
      close items as not done (already cancelled: nothing is written; done: becomes cancelled); of several, one that fails does not stop the others
  atask reopen <n>
      make a done or cancelled item open again
  atask comment <n> <text>|--body-file <path|->
      add a comment to an item
  atask report <n> [<text>|--body-file <path|->] [--replace]
      show an item's report (what was done, in words that can go outside), add text to its end, or --replace it

Talking between sessions:
  atask post <name> <title> [-b <text>|--body-file <path|->] [--thread <name>] [--reply-to <n>]
      add an item to the current thread from a [post] preset (start, question, done …); prints its number
  atask keep-open <reason>|--off [--thread <name>]
      say (or take back) that the thread's session should stay open

Other:
  atask web [--port <n>] [--no-open] [--interval <duration>] [--lan] [--lan-ip <address>]
      serve the items to a browser on this machine (127.0.0.1), with done, comment, status, priority and labels (--lan: for phones on the same network too)
  atask init [dir]
      create .atask/ (database and config.toml) in dir (default: cwd)
  atask config show
      show the workspace in use and the effective config
  atask statuses
      list the statuses: kind (built-in, parked, not in config), description and number of items
  atask labels [add <group> <name> -d <desc> | rm <name> | merge <from> <to> [--apply] | --prune [--apply]]
      list the labels with what they are for, who puts them on and how many items have them; add / rm register a name in a group of [labels]; merge moves items to another label; --prune takes off the labels config.toml does not allow (merge and --prune write only with --apply)
  atask assignees [rename <from> <to> [--apply]]
      list the assignee names and shapes in [assignees] with their kind (person or agent), what each is for and how many unfinished items each has, then the names in use that [assignees] does not allow; rename gives every item assigned to <from> the assignee <to> (a trailing * on both renames by prefix: 'session:*' 'worker:*'; writes only with --apply; updated_at is kept)
  atask backup
      copy the database to <workspace>/backups/ (VACUUM INTO); prints the file
  atask migrate [--apply]
      show what moving an older database (schema version 1 to 7) to the current format would do; --apply moves it
  atask awaiting <thread>
      for scripts: the name of the thread's newest item when it is waiting or in review (else nothing); --format tsv adds the number (name<TAB>number)
  atask counts
      for scripts: thread<TAB>number of items posted as waiting or review, for every thread
  atask open-count <thread>
      for scripts: the number of waiting and review items (- if the thread has no items)
  atask keep <thread>
      for scripts: the thread's keep-open reason (else nothing)
  atask version
      print the version
  atask help
      show this help

Statuses: open (to do), waiting (for an answer), review (for a check), done, cancelled;
  [status] in config.toml adds parked ones (put aside, not in the default list): atask statuses
Labels: [labels] in config.toml can list the labels that may be used, with what each is for: atask labels
Assignees: the assignee is whoever has the turn now; [assignees] in config.toml can list the names that may be
  used, each a person or an agent: atask assignees
Item numbers: <n> is atask-12 or 12. Text for people writes atask-12 (not #12, which reads as a GitHub
  pull request); add, post, tsv and json give the bare number for scripts.

Global flags (before or after the command):
  --db <path>      database file or workspace directory (else ATASK_DB, .atask/ upwards, $XDG_DATA_HOME/atask)
  --format <fmt>   text (default), tsv or json

Exit codes: 0 ok, 1 usage, 2 not found, 3 wrong state, 4 refused by policy
```

`atask -h` and `atask --help` print the same as `atask help`. `atask <command> -h` (or `--help`) prints the usage
line, the summary and one line per flag (the short and long names of a flag share a line; `--db` and `--format`
are left out, `atask help` describes them):

```console
$ atask done -h
Usage: atask done <n>... [-m <note>]
  finish items; the note is kept as a comment on each (already done: nothing is written; cancelled: becomes done); of several, one that fails does not stop the others
Flags:
  -m, --note         note, kept as a comment
```

## Old command names

| Typed | What happens |
|-------|--------------|
| `atask resolve <n> [--note <text>] [--if open]`, `atask close <n> …` | They work as `atask done` for one version (they are not listed by `atask help`). `--note` is `-m`. With `--if open` the command fails with exit code 3 when the item is already `done` or `cancelled`; `--if` takes no other value |
| `atask todo …`, `threads`, `ticket …`, `export …`, `history …`, `import …` | Gone. The command names what to use instead and exits with code 1 |

```console
$ atask resolve 1 --if open
atask: item 1 is already done
  hint: check it with: atask show 1
$ atask todo ls
atask: atask todo is gone: todos are items now
  hint: use atask ls / add / edit / done (atask todo set → atask edit)
```
