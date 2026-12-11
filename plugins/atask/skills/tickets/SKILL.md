---
name: tickets
description: Turn a design into tickets in atask. Write one markdown file per ticket (the item it is part of, acceptance criteria, Blocked by, model hint), register each with atask add, and check the set. Use when a design is done and the work is ready to be handed to workers.
---

# Write tickets and register them

A ticket is an atask item that one worker can finish alone. Split the design so that each ticket has its own
acceptance criteria. The tickets of one design are held together by the item the design was asked for (the
request): every ticket names it on a `part of:` line, so the whole set is one search away. There is no label
for the set.

## The ticket file

One markdown file per ticket, in a scratch directory (not in the repository):

```markdown
# T2. Password reset form

- part of: atask-120          # the item the design was asked for, with every digit
- design: <path to the design and the section>
- repo: <where the work is done>
- model hint: sonnet          # the smallest model that can do it
- Blocked by: T1              # omit when nothing blocks it

## What to do

- Concrete steps, files, interfaces. No open choices left for the worker.

## Acceptance criteria

- Each line can be checked by running a command or reading a result.
- The tests and checks that must pass.

## Out of scope

- Things the worker must not touch.
```

Rules:

- Acceptance criteria are checkable. "Works well" is not one.
- `Blocked by:` names ticket numbers or titles, one line. A ticket that is blocked is registered too; the
  coordinator hands it out when the blocker is done.
- Decide how-to questions in the design. If a ticket still needs a human decision, post a `question` first.

## Register

Register one ticket at a time. Label it with what the config allows for the work, usually the repository where
it is done (`atask labels` lists the allowed labels and what each is for; ask the coordinator when the one you
need is missing). A ticket that waits for an earlier one gets `-s blocked` (the coordinator moves it to open
with `atask edit <n> -s open` when the blocker is done); the others stay open and may start now:

```
atask add 'T1. Login form layout' -l web --body-file ticket-t1.md
atask add 'T2. Password reset form' -l web -s blocked --body-file ticket-t2.md
```

`atask add` prints the item number. Note it next to the ticket; later tickets can say `Blocked by: atask-<number>` (written that way, it is not taken for a GitHub pull request).
If you need the numbers inside the files, register the blocking ticket first, then write the next file.

## Check

```
atask ls --grep 'part of: atask-120' --all
```

Every ticket must be listed, with the right title, labels and status (`blocked` ones are only listed with
`--all`). `--grep` matches any part of the text, so write the number with every digit. Read one back with
`atask show <n>` when the body matters. Then `post` a `done` with the request's number and the list of ticket
numbers.
