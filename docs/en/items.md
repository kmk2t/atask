# Items

[日本語](../ja/items.md) · Other pages: [commands](commands.md) · [configuration](configuration.md) ·
[roles and limits](roles.md) · [working in several sessions](workflow.md) · [scripting](scripting.md)

Everything in atask is an **item**: something that someone has to deal with. A todo, a question from a working
session, a request for approval and a report that work is finished are all items; what differs is the
**status** (what kind of turn it is) and the **assignee** (whose turn it is).

- [Fields](#fields)
- [Status](#status) · [Assignee](#assignee) · [Priority](#priority) · [Labels](#labels) · [Thread](#thread) · [Due date](#due-date) · [Links](#links)
- [Comments](#comments) · [Report](#report) · [Times](#times) · [What is never done](#what-is-never-done)

## Fields

| Field | In tsv / json | Rules | Set with |
|-------|---------------|-------|----------|
| number | `id` | One sequence for everything, starting at 1; never reused | given by `add` / `post` / `keep-open` |
| title | `title` | One line, not empty | `add <title>`, `edit --title` |
| description | `body` | Free text, any length; may be empty | `-b`, `--body-file` |
| status | `status` | `open`, `waiting`, `review`, `done`, `cancelled`, or one added in `[status]` of config.toml ([parked statuses](#parked-statuses)) | `add -s`, `edit -s`, `done`, `cancel`, `reopen` |
| assignee | `assignee` | Any one-line text without tabs; may be empty | `-a` (`edit -a ""` clears it) |
| priority | `priority` | `0` (none) or a number from 1 up; the smaller, the higher | `-p` (`edit -p 0` removes it) |
| labels | `labels` | Any number of one-word labels, kept sorted and unique | `add -l`, `edit -l` / `--unlabel` |
| thread | `thread` | A name without tabs or newlines; may be empty | `--thread` (`edit --thread ""` clears it), `post` |
| due date | `due` | A day, `yyyy-MM-dd`; may be empty | `--due` (`edit --due ""` clears it) |
| links | `links` | Any number of http or https addresses, each once, with a short name or without; in the order they were added | `add --link`, `edit --link` / `--unlink` |
| created, updated, closed | `created_at`, `updated_at`, `closed_at` | Local time with the UTC offset; `closed_at` only while the item is `done` or `cancelled` | by atask |
| report | `report` | Free text that can go outside as it is (checked before it is written); may be empty | `report` |

An item also has **comments** (see [below](#comments)).

## Status

| Status | Meaning | Who moves |
|--------|---------|-----------|
| `open` | To do | The assignee works on it |
| `waiting` | It cannot go on without an answer | The assignee answers |
| `review` | Reported as finished | The assignee checks it |
| `done` | Finished | Nobody |
| `cancelled` | Dropped, with a reason | Nobody |

`open`, `waiting` and `review` are the **unfinished** statuses: what `atask ls` lists. `done` and `cancelled`
are the **finished** ones: `ls` shows them only with `--all`, `--closed` or `-s`.

These five are **built in**: atask's own code gives them their meaning (finished or not, waiting for an answer),
so they cannot be removed. `atask statuses` lists every status with its description and number of items; the
built-in descriptions are these, and `[status.<name>] desc = "…"` in config.toml replaces them
([configuration](configuration.md#status)):

| Status | Description by default |
|--------|------------------------|
| `open` | To do: the assignee moves it forward. |
| `waiting` | Waiting for an answer: the assignee is the one to answer. |
| `review` | Finished work waiting for a check. |
| `done` | Finished. |
| `cancelled` | Closed without being done (the reason is a comment). |

### Parked statuses

config.toml can add statuses of one more kind, **parked**: the item is put aside, such as `backlog` (not now)
or `blocked` (waits for another item).

```toml
[status.backlog]
kind = "parked"
desc = "Not now; moved back with atask edit <n> -s open"
```

A parked item:

- is **not finished**: `closed_at` stays empty, and `reopen` does nothing to it;
- does **not wait for an answer**: `awaiting`, `open-count` and the session tools that read them leave it out;
- is **not in the default lists**: `atask ls` and the "unfinished" list of `atask web` show `open`, `waiting` and
  `review` only. `atask ls -s backlog`, `ls --all` and `atask statuses` (the number) show it.

To take it out again: `atask edit <n> -s open`. The permissions are those of the other statuses: from a parked
status to `done` needs `done`, to `cancelled` needs `cancel`, and from `done` / `cancelled` to a parked one
needs `reopen`.

### A status config.toml no longer lists

When a status is taken out of config.toml, its items keep it; nothing in the database changes.

- **Writing** (`add -s`, `edit -s`, the status of `atask web`) accepts only the statuses of the config: any
  other is refused with exit code 1 and a hint that lists them (`statuses: open, waiting, …, backlog (see: atask statuses)`).
- **Reading** (`ls -s`, the status filter of `atask web`) accepts any one-word name, so the items can be found.
  A name the config lacks prints a warning on stderr (maybe a typo): `atask: warning: status "blocked" is not in
  config.toml (see: atask statuses)`; the exit code stays 0.
- `atask statuses` lists such a status as `not in config`, with its number of items.
- The other fields of the item (assignee, labels, comments …) can still be changed. Giving it a status of the
  config (`atask edit <n> -s open`) makes it an ordinary item again.

### Changing the status

There is no fixed path: any status can follow any other. An item can also be created in any status
(`atask add … -s waiting`; `post` creates `done`, `waiting` or `review` items depending on the preset).

| Command | From | To | Notes |
|---------|------|----|-------|
| `atask edit <n> -s <status>` | any | any | Leaves no comment. To `done` it also needs the `done` permission, to `cancelled` `cancel`, and from `done` / `cancelled` to anything else `reopen` (see [roles and limits](roles.md)) |
| `atask done <n> [-m <note>]` | `open`, `waiting`, `review`, `cancelled` | `done` | The note becomes a comment. On a `done` item: nothing is written, the note included |
| `atask cancel <n> -m <reason>` | `open`, `waiting`, `review`, `done` | `cancelled` | The reason is required and becomes a comment. On a `cancelled` item: nothing is written |
| `atask reopen <n>` | `done`, `cancelled` | `open` | On an unfinished item: nothing is written |
| `atask keep-open --off` | `open` (the thread's `keep` items) | `done` | |

A command that finds nothing to change still succeeds (exit code 0) and prints the number. Whenever the status
becomes `done` or `cancelled` the closing time is recorded; whenever it leaves them, the closing time is cleared.

The usual movements:

```
open ──(edit -s waiting)──► waiting ──(done -m "<answer>")───► done
open ──(edit -s review)───► review  ──(done -m "<checked>")──► done
open / waiting / review ──(cancel -m "<reason>")──► cancelled
done / cancelled ──(reopen)──► open
```

### Reading the status together with the assignee

```sh
atask ls -s waiting,review     # everything that is stuck on someone
atask ls -a alice              # everything that is alice's turn
atask ls -s open               # what is to do
atask ls -s review -l feature  # reports to check, of one kind
```

## Assignee

The assignee is whoever has the turn now: the one who moves an open item forward, answers a waiting one or
checks one in review. An item that just sits there (nobody has to act yet) has no assignee. The assignee is a
name — a person's name, a role (`lead`), the name of a session — and has nothing to do with the acting **role**
(the role decides what a command may do; the assignee only says whose turn it is).

- Without [`[assignees]`](configuration.md#assignees) any name may be used. With it, `add -a` and `edit -a`
  refuse the names it does not list (exit code 1), and each name is a **person** or an **agent**.
- `atask ls -a <who>` matches the whole text exactly; `atask ls -a ""` lists the items nobody has;
  `atask ls --who people|agents|nobody` lists them by kind.
- `atask edit <n> -a <who>` hands an item over; `-a ""` clears the assignee.
- `post` sets the assignee from the preset (`[post] question = { status = "waiting", assignee = "lead" }`).
- `atask assignees` lists the names with their numbers of items; `atask assignees rename` renames one on every
  item.

### Whose turn it is: the board

[`atask board`](commands.md#board) (and the Now view of `atask web`) puts every unfinished item in one place by the
status and the kind of its assignee:

| | open | waiting, review |
|---|---|---|
| assigned to a person | Waiting for people (to do) | Waiting for people (to answer or check) |
| assigned to an agent | In progress | Waiting for an answer or a check |
| nobody | Not assigned (counted) | Waiting for an answer or a check |

Parked items are counted apart ("Put aside").

## Priority

A number from 1 up; the smaller, the higher. It is optional: `0` means "none" and is what tsv and json print
for an item without one. `atask ls` puts items with a priority first (1, 2, 3 …), then the ones without, each
group with the most recently updated first. `-p 0` removes a priority. A negative number is refused.

## Labels

A label is one word. An item can have any number of them.

- At most 40 characters; no spaces and no commas; not starting with `-`, `+` or `@` (lists write `+label` and
  `@assignee`).
- `-l a,b` and `-l a -l b` are the same. `add -l` sets them, `edit -l` **adds**, `edit --unlabel` removes.
- `atask ls -l a,b` lists the items that have every one of the labels.

Labels are free, but three kinds have a meaning to atask:

| Label | Meaning |
|-------|---------|
| the name of a `[post]` preset (`start`, `decision`, `question`, `request`, `blocker`, `done` by default) | Put on by `atask post <name>`. `awaiting` reports it as the reason a thread waits, and `counts` counts the items that carry the label of a preset that waits |
| `keep` | The keep-open mark of a thread (`atask keep-open`). `awaiting` skips these items. Do not use the label for anything else; a preset cannot be named `keep` |
| a guard label (`[policy] guard_labels`) | Protects the item from roles marked `guarded`; see [roles and limits](roles.md#guard-labels) |

A common use that atask knows nothing about: a label for the repository where the work is done (`-l web`); the tickets of one design name the item they are part of (`part of: atask-18`), and the ones that wait
for another ticket get the status `blocked`, the open ones may be started ([working in several
sessions](workflow.md#tickets)).

### Allowed labels and what they are for

Free labels pile up: after a while nobody knows what `bug`, `later` or an old series name was for.
`[labels]` in config.toml ([configuration](configuration.md#labels)) lists the labels that may be used, each with
what it is for (`desc`) and who puts it on (`by`). Without it, any label may be used.

With `[labels]`, a label may be put on an item when it is

- in `[labels.names]`,
- **registered** in a group of `[[labels.groups]]` (a repository, a series of tickets …) with
  `atask labels add <group> <name> -d '<what it is for>'`, by a role in the group's `register`, or
- a label atask gives a meaning to (the table above).

Only labels being put on are checked: `add -l`, `edit -l` and adding a label in `atask web`. A refused label is
exit code 1, with a hint:

```console
$ atask add "Fix the docs" -l kaizn
atask: label "kaizn" is not in [labels] (config.toml)
  hint: did you mean kaizen?
        to register it: atask labels add repo kaizn -d '<what it is for>'
        ask the lead to add it to [labels] in config.toml
$ atask edit 12 -l backlog
atask: label "backlog" is not allowed (labels.deny)
  hint: backlog is a status: atask edit <n> -s backlog
```

The hint has a near name (at most two edits away, or, from three characters, one containing the other; up to three), the command that
registers the label when your role may, and the `how_to_add` text of the config.

Labels an item already has are not checked: an item with a label `[labels]` no longer allows can be changed as
usual, `atask ls -l <label>` finds it and `atask edit <n> --unlabel <label>` takes the label off.

`atask labels` lists every label with its kind, description, who puts it on, the number of unfinished and of all
items that have it and the last time one of them changed. It also tidies them: `atask labels merge <from> <to>`
moves the items of one label to another (two spellings of one thing), and `atask labels --prune` takes off the
labels the config does not allow. Both change nothing without `--apply`, and with it copy the database to
`backups/` first and keep `updated_at` ([commands](commands.md#labels)).

## Parts and blockers

An item has no field for its parent or for what it waits for. Two kinds of line in the description say it, and the
Map view of [`atask web`](commands.md#web) reads them:

```
- part of: atask-<n>
- blocked by: atask-<n>, T2
```

- The line starts with `part of:` or `blocked by:` (`ブロック:` is the same), after an optional list mark (`-`, `*`, `+`).
  Upper and lower case are the same, and the colon may be full width.
- `part of:` takes one number, right after the colon. The parent shows how many of its parts are done; cancelled ones
  are not counted.
- `blocked by:` takes every `atask-<n>` on the line, and ticket names such as `T2` or `API-3` outside parentheses. A
  name means the item with the same parent whose title starts with it (`T2. Write the exporter`). A line that
  starts with `none` (or `なし`) names nothing.
- Only unfinished blockers are shown. The lines change nothing else: the status stays what you set, and the commands
  do not read them.

## Thread

A thread is the name of one piece of work: typically one task done by one agent session, such as `web__login`.
Items of a thread read as a conversation between that session and whoever coordinates it
(`atask ls --thread web__login --all`). The thread is optional: a plain todo has none.

**The current thread** is decided in this order:

1. `--thread <name>` on the command.
2. The environment variable named by `[thread] env` (default `ATASK_THREAD`), when it is set and not empty.
3. The first `[[thread.rules]]` entry in the config whose pattern matches the working directory
   ([configuration](configuration.md#thread)).

Otherwise there is no current thread. `atask config show` prints what it is (`thread:`).

| Command | Uses the current thread |
|---------|-------------------------|
| `post`, `keep-open` | Yes; they fail (exit code 1) when there is none |
| `ls --mine` | Yes; fails when there is none |
| `add`, `edit` | No. The item gets a thread only from `--thread` |
| `ls --thread <name>`, `awaiting`, `open-count`, `keep` | They take the name |

```console
$ cd web/login/src && atask config show | head -5
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      lead
thread:    web__login
$ cd web/login && ATASK_THREAD=other__thread atask config show | head -5
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      lead
thread:    other__thread
```

(Each run from `~/work`, with the rule `pattern = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'`,
`template = "{repo}__{task}"`.)

A thread is not created or closed: it exists as long as an item names it. Session managers ask about a thread
with [`awaiting`, `counts`, `open-count` and `keep`](scripting.md#commands-for-session-managers).

## Due date

An item can have one due date, a day without a time (`--due 2027-01-08`). It is the day to have the item done
by, or the day to look at it again, such as "wait a week before taking this update" or "see whether the limit
is back"; the title or the description says which.

- `atask ls --due-by today` lists the unfinished items whose day has come or gone by, and `--sort due` puts the
  earliest first ([ls](commands.md#ls)).
- Nothing happens by itself on that day: atask sends no reminder and changes no status, and the usual order of
  `atask ls` stays as it is.
- `atask ls` shows it as `due:2027-01-08`.

## Links

An item can have any number of links: the pull request, the run, the commit, the document it is about. A link is
an address and, if you like, a short name:

```sh
atask edit 12 --link 'https://github.com/example/web/pull/19 PR 19' --link https://example.com/notes
atask edit 12 --unlink https://example.com/notes
```

- Only `http` and `https` addresses are taken, so a page may show a link as it is; `javascript:`, `file:` and the
  like are refused. So is an address with a user name or a password in it (`https://name:password@…`).
- Each address is there once. Adding it again with another name changes the name.
- Links are for finding things. What was done goes into the [report](#report), which is checked for words that
  must not go outside; links are not.

## Comments

A comment belongs to one item and records **who** wrote it (the acting role) and **when**.

- `atask comment <n> <text>` adds one; so do the notes of `done -m` and `cancel -m`.
- `atask show <n>` lists them from the oldest; `ls` does not show them.
- Adding a comment moves the item's `updated_at`, so the item comes up in `ls` and in `--since`.
- Comments cannot be edited or removed.

```console
$ atask show 12
atask-12 [done] Login form
assignee: lead
labels:   done
thread:   web__login
created:  2026-11-30T19:32:39+09:00
updated:  2026-11-30T19:32:39+09:00
closed:   2026-11-30T19:32:39+09:00

PR #5, merged as abc1234

-- lead, 2026-11-30T19:32:39+09:00
checked; it is merged
```

## Report

The report is what was done on the item and what was found: pull requests, releases, Actions runs, findings.
It answers two needs: reading later what an item came to, in one place, and pasting the background into a
GitHub pull request or issue, or a document, as it is.

| Field | Says | Example |
|-------|------|---------|
| description (`body`) | what to do | the request, the place to work, the acceptance criteria |
| comments | the conversation | answers, approvals, progress notes |
| report | what was done | "Added the login form: https://github.com/example/web/pull/19. Found: sessions last 30 days." |

- `atask report <n> <text>` adds to its end (one empty line between), so people and sessions can add to the
  same report; `--replace` puts the text in its place. See [report](commands.md#report).
- Before anything is written, the whole report is checked with the rules of the agent plugin's outbound guard:
  no atask item numbers, no `#` with a number (write GitHub issues and pull requests as URLs), no thread names,
  no report labels such as `[done]`, nothing in [`[outbound]`](configuration.md#outbound). What only this
  workspace knows goes in a comment or the description.
- `atask show` prints it after the description; `ls --grep` searches it; `--format json` of `ls` and `show`
  carry it.

A session that finishes work adds to the report of the item it was given (the ticket, the request) before it
reports `done`: see [working in several sessions](workflow.md).

## Times

Times are written in local time as ISO 8601 with the UTC offset (`2026-11-30T19:32:39+09:00`).

- `created_at` never changes.
- `updated_at` moves when a field actually changes and when a comment is added.
- `closed_at` is the moment the item became `done` or `cancelled`; it is empty (`null` in json) otherwise.
- `atask ls --since <day>` compares against `updated_at`.

## What is never done

- **Nothing is deleted.** An item that is not needed is cancelled with a reason.
- **Every write names one item by its number,** so several agents can write at the same time without
  overwriting each other. `done` and `cancel` given several numbers still write one item at a time. (Apart from
  `keep-open --off`, which closes the keep items of its own thread, only the label and assignee clean-ups with
  `--apply` change many items at once.)
- **No history table.** What remains is the item's times and its comments. The database is copied before the
  first write of each day ([backups](configuration.md#backups)).
