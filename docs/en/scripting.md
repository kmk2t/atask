# Scripting

[日本語](../ja/scripting.md) · Other pages: [commands](commands.md) · [items](items.md) ·
[configuration](configuration.md) · [roles and limits](roles.md) · [working in several sessions](workflow.md)

What a script (or an agent) can rely on: the output formats, the exit codes, and the four read-only commands
made for session managers.

- [Output formats](#output-formats) · [What each command prints](#what-each-command-prints)
- [Exit codes](#exit-codes) · [Error messages](#error-messages)
- [Commands for session managers](#commands-for-session-managers) · [Writing from several processes](#writing-from-several-processes)

## Output formats

Every command accepts `--format text|tsv|json` (before or after the command name). An unknown format is an
error (exit code 1).

| Format | For | Notes |
|--------|-----|-------|
| `text` (default) | People | The layout may change. Do not parse it. Item numbers are written `atask-12` (`ls` included) |
| `tsv` | Shell scripts | One record per line, fields separated by a tab, no header line. Within a major version the columns keep their places; new ones are added at the end of the line, so read them by number from the left |
| `json` | Programs | Indented with two spaces; `<`, `>` and `&` are not escaped. Within a major version the keys stay; new ones may be added |

**tsv escaping.** So that a record is always one line, a backslash, a tab, a newline and a carriage return
inside a field are written as `\\`, `\t`, `\n` and `\r`:

```console
$ atask add 'a	b' -b 'line1
line2 with \ backslash' && atask show 3 --format tsv
3
3	open	0	a\tb				2026-11-30T19:41:30+09:00	2026-11-30T19:41:30+09:00		line1\nline2 with \\ backslash			
```

**Empty values.** In tsv, an empty assignee, thread, due date or closing time is an empty field, labels are
joined with commas, and `priority` is `0` when there is none. In json, `closed_at` is `null` while the item is
not finished, `labels` and `links` are always arrays, `due` is `""` and `priority` is `0` when there is none.

**Links** are one field in tsv: one link per line (so `\n` between them, by the escaping above), each the URL
and then, after a space, its name if it has one. In json each is `{"url": "…", "name": "…"}`, with `""` for no
name.

**Times** are local time in ISO 8601 with the UTC offset: `2026-11-30T19:32:39+09:00`.

## What each command prints

Output goes to stdout; errors and warnings go to stderr.

| Command | `text` | `tsv` | `json` |
|---------|--------|-------|--------|
| `add`, `post`, `edit`, `done`, `cancel`, `reopen`, `comment`, `report <n> <text>` | the item's number | the same | `{"id": 12}` |
| `report <n>` | the report (nothing when empty) | `number<TAB>report` (tsv-escaped) | `{"id": 12, "title": "…", "report": "…"}` |
| `keep-open <reason>` | the keep item's number | the same | `{"ids": [11], "keep_open": "<reason>", "thread": "<thread>"}` |
| `keep-open --off` | the numbers that were closed, one per line (nothing when there were none) | the same | `{"ids": [11], "keep_open": null, "thread": "<thread>"}` (`"ids": []` when there were none) |
| `ls` | one line per item (see [commands](commands.md#ls)) | twelve columns per item | an array of items, each with `body` and `report` |
| `show` | the fields, the description, the comments | one line: the first ten columns of `ls`, then `body`, `report`, `due` and `links` | the item with `body`, `report` and `comments` |
| `awaiting <thread>` | the name, or nothing | `name<TAB>number`, or nothing | `{"id": 8, "kind": "question", "thread": "…"}`; `id` and `kind` are `null` when nothing waits |
| `counts` | `thread<TAB>count` per thread | the same | `[{"thread": "…", "count": 1}, …]` |
| `open-count <thread>` | a number, or `-` | the same | `{"open": 1, "thread": "…"}`; `open` is `null` when the thread has no items |
| `keep <thread>` | the reason, or nothing | the same (tsv-escaped) | `{"keep_open": "<reason>", "thread": "…"}`; `null` when not set |
| `config show` | the workspace, the role, the thread, then the config as TOML | `key<TAB>value` lines: `workspace`, `database`, `config_file`, `config_exists`, `found_by`, `role`, `thread` | those keys plus `config` |
| `backup` | the file | the same | `{"file": "…"}` |
| `init` | the workspace directory | the same | the same (plain text) |
| `migrate` | a report | `key<TAB>value` lines | one object |
| `version`, `help` | text | the same | the same |

### ls

The twelve tsv columns, in order:

```
id  status  priority  title  assignee  labels  thread  created_at  updated_at  closed_at  due  links
```

```console
$ atask ls --thread web__login --all --format tsv
7	done	0	Login form		start	web__login	2026-11-30T19:32:38+09:00	2026-11-30T19:32:38+09:00	2026-11-30T19:32:38+09:00		
8	done	0	Password reset in the first version?	lead	question	web__login	2026-11-30T19:32:38+09:00	2026-11-30T19:32:38+09:00	2026-11-30T19:32:38+09:00		
9	done	0	Create the PR	lead	request	web__login	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00		
10	done	0	Handle reset in the next version?	carol	question	web__login	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00		
11	done	0	dev server (npm run dev) is running		keep	web__login	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00		
12	done	0	Login form	lead	done	web__login	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00	2026-11-30T19:32:39+09:00		
```

The titles are whole in tsv and json (only `text` cuts them at 60 characters). The json form of an item:

```json
{
  "id": 2,
  "status": "open",
  "priority": 0,
  "title": "Update the CI image",
  "assignee": "bob",
  "labels": [],
  "thread": "",
  "due": "2027-01-08",
  "links": [
    {
      "url": "https://github.com/example/web/pull/19",
      "name": "PR 19"
    }
  ],
  "created_at": "2026-11-30T19:32:35+09:00",
  "updated_at": "2026-11-30T19:32:35+09:00",
  "closed_at": null,
  "body": "",
  "report": ""
}
```

An empty result is no output in tsv and `[]` in json; the exit code is 0 either way.

### show

tsv, on one line: the first ten columns of `ls`, `body` and `report` as the eleventh and twelfth, and `due` and
`links` as the thirteenth and fourteenth; the comments are not included. json: the item
with a `comments` array, oldest first:

```console
$ atask show 1 --format json
{
  "id": 1,
  "status": "done",
  "priority": 0,
  "title": "Write the release notes (v1.2)",
  "assignee": "",
  "labels": [
    "release"
  ],
  "thread": "",
  "due": "",
  "links": [],
  "created_at": "2026-11-30T19:32:35+09:00",
  "updated_at": "2026-11-30T19:32:36+09:00",
  "closed_at": "2026-11-30T19:32:36+09:00",
  "body": "",
  "report": "",
  "comments": [
    {
      "id": 1,
      "author": "human",
      "body": "Draft is in docs/notes.md",
      "created_at": "2026-11-30T19:32:36+09:00"
    },
    {
      "id": 2,
      "author": "human",
      "body": "- target: v1.2\n- due: Friday",
      "created_at": "2026-11-30T19:32:36+09:00"
    },
    {
      "id": 3,
      "author": "human",
      "body": "published",
      "created_at": "2026-11-30T19:32:36+09:00"
    }
  ]
}
```

`author` is the role that wrote the comment. A comment's `id` is its own sequence, not an item number.

## Exit codes

| Code | Meaning | Examples |
|------|---------|----------|
| `0` | Done. Also when there was nothing to do: `done` on a `done` item, `reopen` on an unfinished one, an `edit` that changes nothing, a list with no matches, `keep-open --off` without a mark | |
| `1` | Wrong usage or a config error; also any failure without a class of its own (a file that cannot be read, a database error) | unknown command or flag, a missing or extra argument, an unknown status or format, an invalid label, `cancel` without `-m`, an empty comment, no current thread for `post` / `keep-open` / `ls --mine`, an unknown `post` name, a broken `config.toml`, a database from a newer atask |
| `2` | Not found | an item number that does not exist |
| `3` | The thing is not in a state that allows the change | a database of schema version 1 to 4 (run `atask migrate`); `resolve` / `close` with `--if open` on a finished item |
| `4` | Refused by the policy | the role's deny list, a guard label ([roles and limits](roles.md)); a write while `ATASK_DB` and the current directory disagree ([configuration](configuration.md#when-atask_db-and-the-current-directory-disagree)) |

```console
$ atask show 999
atask: item atask-999 not found
  hint: list items with: atask ls --all
$ echo $?
2
$ atask resolve 1 --if open
atask: item 1 is already done
  hint: check it with: atask show 1
$ echo $?
3
$ ATASK_ROLE=worker atask cancel 13 -m x
atask: role "worker" may not do cancel (policy.roles.worker.deny)
  hint: ask someone with role lead or designer to do it
$ echo $?
4
```

When a command fails, nothing was written. (`-h` on a command exits with 0.)

When several things are wrong at once, the first check that fails decides the code: the arguments (1), then a
guard label among the labels being added or removed (4), then the deny list (4), then whether the item exists
(2), then a guard label on the item (4).

## Error messages

A failure prints two lines on stderr, and nothing on stdout:

```
atask: <what is wrong>
  hint: <what to do about it>
```

The hint line is left out for the few errors that have none. The texts are for people (and agents) to read;
scripts should branch on the exit code, not on the text.

A warning does not change the exit code: `atask: warning: the daily backup failed (the change is still
written): …`.

## Commands for session managers

A script that starts agents and waits for them can poll these four every few seconds. They never write, they
are not limited by the policy, each is one small query, and a thread that does not exist is not an error: it
answers "nothing" with exit code 0, so a polling loop needs no special case.

| Question | Command | Answer |
|----------|---------|--------|
| Did any session write something that needs an answer? | `atask counts` | `thread<TAB>count` for every thread: its items that carry the label of a preset that waits (`question`, `request`, `blocker`, `done` by default), whatever their status now. Remember the numbers; a count that **grew** means a new one was posted |
| Is this session waiting for an answer or a check? | `atask awaiting <thread> --format tsv` | `name<TAB>number` when the thread's newest item (keep items aside) is `waiting` or `review`; otherwise nothing. The name is the item's preset label, or its status when it has none |
| Is anything of this thread still unanswered or unchecked? | `atask open-count <thread>` | The number of its `waiting` and `review` items; `-` when the thread has no items at all. `open` items are not counted, so a todo tied to the thread does not keep a session open |
| Should the session stay open? | `atask keep <thread>` | The keep-open reason, or nothing |

The usual loop:

1. A session posts (`atask post question …`): `counts` grows for its thread.
2. The manager reads `awaiting <thread> --format tsv` for the name and the number, and shows the item
   (`atask show <number> --format tsv` or `json`).
3. Someone answers: `atask done <number> -m "<answer>"`. `awaiting` then prints nothing (unless a newer item
   waits).
4. A session is closed only when `open-count` is `0` or `-` and `keep` prints nothing.

```console
$ atask counts
web__login	1
web__readme	0
$ atask awaiting web__login --format tsv
question	8
$ atask open-count web__login
1
$ atask done 8 -m "No. Leave it out."
8
$ atask awaiting web__login
$ atask counts
web__login	1
web__readme	0
$ atask open-count web__login
0
```

Things to know:

- `awaiting` looks only at the **newest** item of the thread. If an older item still waits but a newer one is
  a plain record (`start`, `decision`), `awaiting` prints nothing while `open-count` is above 0.
- The assignee is not part of any of these: an item handed to someone else (`edit -a carol`) still counts as
  waiting for its thread.
- `counts` goes by labels, so items made with `atask add -l question --thread …` count as well, and the list
  includes every thread that has an item (with `0` when none carries such a label).
- In its default `text` format `awaiting` prints the name only; ask for `tsv` or `json` to get the number.

[contrib/herdr/](../../contrib/herdr/) has shell functions built on these four
([atask-herdr.sh](../../contrib/herdr/atask-herdr.sh)) and a test that pins their output.

## Writing from several processes

- Every write is one transaction on one item named by its number; there is no read-modify-write across
  commands to get wrong.
- Writers queue: a process waits up to 5 seconds for another's write to finish before it gives up with an
  error (exit code 1).
- Numbers are handed out by the database, so two sessions adding at the same moment get different numbers.
  Use the number a command prints rather than guessing the next one:

  ```sh
  n=$(atask post question "Which format?" -b "csv or json")
  ```

- Commands that find the work already done succeed without writing, so retrying `done` is safe. `add` and
  `post` are not idempotent: running them twice creates two items.
