# Working in several sessions

[日本語](../ja/workflow.md) · Other pages: [commands](commands.md) · [items](items.md) ·
[configuration](configuration.md) · [roles and limits](roles.md) · [scripting](scripting.md)

How to set atask up for several agent sessions and the person or session that coordinates them, and what a
piece of work looks like from start to finish. The outputs were produced by running the commands in a
workspace at `~/work` with the config below.

- [Three roles](#three-roles) · [The config](#the-config) · [Starting a session](#starting-a-session)
- [A piece of work, start to finish](#a-piece-of-work-start-to-finish)
- [Items only the lead may close](#items-only-the-lead-may-close) · [Tickets](#tickets)
- [Who runs what](#who-runs-what)

## Three roles

| Role | Does | In atask |
|------|------|----------|
| **lead** (the coordinator) | Decides what is done, answers questions, approves, checks finished work, closes items | Not limited. Is the assignee of everything that waits |
| **worker** | Does one piece of work in its own thread; reports, asks, and waits for answers | Posts, comments, changes and finishes its own items; cannot `add`, `cancel` or `reopen`; cannot change or close protected items |
| **designer** | Splits work into tickets before it starts | Like the worker, and can also `add` (the tickets), `cancel` and `reopen` |

The names are only examples: a role is whatever string the session is started with.

## The config

`~/work/.atask/config.toml`:

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "lead"

[thread]
env = "ATASK_THREAD"

[[thread.rules]]
pattern  = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'
template = "{repo}__{task}"

[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting", assignee = "lead" }
request  = { status = "waiting", assignee = "lead" }
blocker  = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }

[policy]
guard_labels = ["feature"]

[policy.roles.worker]
deny    = ["add", "cancel", "reopen"]
guarded = true

[policy.roles.designer]
deny    = []
guarded = true
ask     = "ask the lead: comment on the item and set it to review"
```

- `default_role = "lead"`: a plain shell (the person) is the lead; sessions get `ATASK_ROLE`.
- The thread rule makes a session started by hand in `~/work/<repo>/<task>/` land in the thread
  `<repo>__<task>`, the same name a session manager would pass in `ATASK_THREAD`.
- Everything that waits is assigned to `lead`, so `atask ls -a lead` is the lead's list.
- `feature` is the guard label: items that carry it can be changed and closed only by the lead.

A stricter variant, without guard labels, lets workers only report (this is the one in
[contrib/herdr/config.example.toml](../../contrib/herdr/config.example.toml)):

```toml
[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]
ask  = "ask the manager (post a request)"

[policy.roles.designer]
deny = ["edit", "done", "cancel", "reopen"]
ask  = "ask the manager (post a request)"
```

## Starting a session

Whatever starts an agent gives it its thread and its role:

```sh
cd ~/work/web/login
ATASK_THREAD=web__login ATASK_ROLE=worker <agent command>
```

Tell the agent, in its instructions, the few commands it needs (the worker column of
[who runs what](#who-runs-what)) and that an answer arrives as a comment on the item it posted.

atask does not deliver anything: it is a shared list. The lead learns that something waits by looking
(`atask ls -s waiting,review`) or through a script that polls
([scripting](scripting.md#commands-for-session-managers)); the worker learns the answer by reading its item
(`atask show <n>`), or because the lead's tooling passes the answer on.

## A piece of work, start to finish

**1. The worker says it started**, and asks what it cannot decide. A `start` is only a record (filed as
`done`); a `question` waits for the lead.

```console
$ export ATASK_THREAD=web__login
$ ATASK_ROLE=worker atask post start "Login form"
7
$ printf '%s\n' "1. Include password reset? → suggested: no (there is no mail service yet)" | ATASK_ROLE=worker atask post question "Password reset in the first version?" --body-file -
8
```

**2. The lead sees what waits and answers.** The note of `done` is the answer; it stays on the item as a
comment.

```console
$ atask ls -s waiting,review
atask-3    P2 [waiting] Fix the typo in the README +docs +small @alice (web__readme)
atask-8       [waiting] Password reset in the first version? +question @lead (web__login)
$ atask ls -a lead
atask-8       [waiting] Password reset in the first version? +question @lead (web__login)
$ atask show 8
atask-8 [waiting] Password reset in the first version?
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:32:38+09:00
updated:  2026-11-30T19:32:38+09:00

1. Include password reset? → suggested: no (there is no mail service yet)
$ atask done 8 -m "No. Leave it out."
8
```

A question the lead cannot answer alone is handed on instead of closed: `atask edit <n> -a carol`. It stays
`waiting`, so the thread still counts as waiting.

**3. The worker asks for approval** before a step that needs one, and the lead approves.

```console
$ ATASK_ROLE=worker atask post request "Create the PR" -b "branch: feature/login, checked: make test"
9
$ atask done 9 -m "approved: create the PR"
9
```

A refusal is an answer too: `atask done 9 -m "not yet: fix the failing test first"`. To keep the item open
while answering, use `atask comment 9 "…"` and leave it `waiting`.

A follow-up can point at the item it continues (`--reply-to` adds `→ atask-8` to the description). Here the lead
hands the new question to someone else before it is answered; for the session it is still waiting:

```console
$ ATASK_ROLE=worker atask post question "Handle reset in the next version?" --reply-to 8
10
$ atask edit 10 -a carol
10
$ atask awaiting web__login --format tsv
question	10
$ atask done 10 -m "No. Leave it out."
10
```

**4. While something must keep running**, the worker says so; a session manager will not close the session.

```console
$ ATASK_ROLE=worker atask keep-open "dev server (npm run dev) is running"
11
$ atask keep web__login
dev server (npm run dev) is running
$ ATASK_ROLE=worker atask keep-open --off
11
```

**5. The worker reports that it is finished.** First, when it was given an item (a ticket, a request), it adds
what it did to that item's [report](items.md#report), in words that can go outside as they are (pull requests as
URLs, no item numbers or local paths); the done report can then say where it is. The done report is filed as
`review`: it is the lead's turn to check.

```console
$ ATASK_ROLE=worker atask report 3 "Added the login form: https://github.com/example/web/pull/5"
3
```

```console
$ ATASK_ROLE=worker atask post done "Login form" -b "PR #5, merged as abc1234"
12
$ atask ls -s review
atask-12      [review] Login form +done @lead (web__login)
```

**6. The lead checks and closes it.**

```console
$ atask done 12 -m "checked; it is merged"
12
```

**The whole thread**, in order (`--mine` is the session's own thread):

```console
$ ATASK_ROLE=worker atask ls --mine --all
atask-7       [done] Login form +start
atask-8       [done] Password reset in the first version? +question @lead
atask-9       [done] Create the PR +request @lead
atask-10      [done] Handle reset in the next version? +question @carol
atask-11      [done] dev server (npm run dev) is running +keep
atask-12      [done] Login form +done @lead
```

Nothing of the thread is `waiting` or `review` any more and no keep-open is set, so the session can be closed:

```console
$ atask open-count web__login
0
$ atask keep web__login
```

When a worker is stuck, it posts a `blocker` (what it wants to do, the command, why it failed, what is
affected) and goes on with what it can:

```console
$ ATASK_ROLE=worker atask post blocker "Cannot connect to the test database" --thread web__export
14
```

## Items only the lead may close

The lead labels the items that are its own to close — here feature requests — with the guard label. Workers
and designers can read them, comment on them and say "ready to check", and nothing else.

```console
$ atask add "Export as CSV" -l feature -a lead
13
$ ATASK_ROLE=worker atask done 13 -m "implemented; PR #7"
atask: role "worker" may not done item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
$ ATASK_ROLE=worker atask comment 13 "implemented; PR #7"
13
$ ATASK_ROLE=worker atask edit 13 -s review
13
$ atask ls -s review -l feature
atask-13      [review] Export as CSV +feature @lead
$ atask show 13
atask-13 [review] Export as CSV
assignee: lead
labels:   feature
created:  2026-11-30T19:32:40+09:00
updated:  2026-11-30T19:32:41+09:00

-- worker, 2026-11-30T19:32:41+09:00
implemented; PR #7
$ atask done 13 -m "checked; it is merged"
13
```

Items without the label stay free: a worker changes and finishes them itself.

```console
$ ATASK_ROLE=worker atask edit 14 -a lead -p 1
14
$ ATASK_ROLE=worker atask done 14 -m "fixed the connection settings"
14
```

The full rules, with a table of every operation, are in [roles and limits](roles.md).

## Tickets

atask has no ticket type. A ticket is an item whose description names the item the design was asked for
(`part of: atask-18`), so one search lists a design's tickets; it is labelled like any other item, usually with
the repository where the work is done. The order is written in the descriptions (`blocked by: T1`). A ticket
that waits for another one gets the status `blocked` (a parked status you add in `[status]`, see
[configuration](configuration.md#status)); the open ones may be started.

Below: the request is item 18; the designer adds one item per ticket (a long description would come from a
file, `--body-file t1.md`); the lead lists the tickets of the request, hands T1 to a session (assignee and
thread); the worker says "finished, please check" by putting it in review; the lead closes it and opens the
next one. `--grep` matches any part of the text, so the number is written with every digit.

```console
$ atask add "Export to CSV" -l web
18
$ ATASK_ROLE=designer atask add "T1. Decide the export format" -l web -b "- part of: atask-18"
19
$ ATASK_ROLE=designer atask add "T2. Write the exporter" -l web -s blocked -b "- part of: atask-18
- blocked by: T1"
20
$ atask ls --grep "part of: atask-18"
atask-19      T1. Decide the export format +web
$ atask ls --grep "part of: atask-18" --all
atask-20      [blocked] T2. Write the exporter +web
atask-19      T1. Decide the export format +web
$ atask edit 19 -a worker --thread web__export-format
19
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask ls --mine
atask-19      T1. Decide the export format +web @worker
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask post start "Export format"
21
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask edit 19 -s review
19
$ atask open-count web__export-format
1
$ atask ls -s review
atask-19      [review] T1. Decide the export format +web @worker (web__export-format)
$ atask done 19 -m "PR #9, merged as def5678"
19
$ atask open-count web__export-format
0
$ atask edit 20 -s open
20
$ atask ls --grep "part of: atask-18"
atask-20      T2. Write the exporter +web
```

An item with a thread that is in `review` counts for that thread: `open-count` stays above 0 until the lead
closes it.

## Who runs what

| | Lead | Worker / designer |
|---|------|-------------------|
| See what to do | `atask ls -a lead`, `atask ls -s waiting,review` | `atask ls --mine --all` (its own thread, in order) |
| Start | `atask add "<title>" -a <who> -l <label>` (a todo); `-l feature` for a protected one | `atask post start "<task>"` |
| Record a choice it made | | `atask post decision "<what>" -b "<why>"` |
| Ask | | `atask post question "<title>" --body-file -` (with a suggested answer) |
| Ask for approval | | `atask post request "<what>" -b "<details>"` |
| Say it is stuck | | `atask post blocker "<what>" --body-file -` |
| Answer | `atask show <n>`, then `atask done <n> -m "<answer>"` | read it: `atask show <n>` |
| Hand on | `atask edit <n> -a <who>` | |
| Add to something | `atask comment <n> "<text>"` | `atask comment <n> "<text>"` |
| Keep the session open | reads `atask keep <thread>` | `atask keep-open "<reason>"`, later `atask keep-open --off` |
| Record what was done | `atask report <n> "<text>"` | `atask report <n> "<text>"` on the item it was given, before reporting finished |
| Report finished | | `atask post done "<task>" -b "<result>"`; on a protected item: `atask comment <n> "<result>"` and `atask edit <n> -s review` |
| Check and close | `atask ls -s review`, `atask done <n> -m "<checked>"` | |
| Drop | `atask cancel <n> -m "<reason>"` | designer: `atask cancel <n> -m "<reason>"` (unprotected items) |
| Bring back | `atask reopen <n>` | designer: `atask reopen <n>` (unprotected items) |

[contrib/herdr/](../../contrib/herdr/) is a worked example of a session manager built on this: a script that
starts one agent per task in a terminal tab, waits for the ones that post something, and closes them when
`open-count` is `0` and `keep` is empty.
