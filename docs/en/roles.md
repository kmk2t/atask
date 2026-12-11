# Roles and limits

[日本語](../ja/roles.md) · Other pages: [commands](commands.md) · [items](items.md) ·
[configuration](configuration.md) · [working in several sessions](workflow.md) · [scripting](scripting.md)

When several sessions share one workspace, each can be given a **role**, and the config can say what each role
may not do. There are two kinds of limit, and both apply:

- a **deny list** per role: operations the role may never do (`[policy.roles.<role>] deny`);
- **guard labels**: labels that protect an item from the roles marked `guarded` (`[policy] guard_labels`).

This guards against mistakes — an agent closing an item that was not its to close. **It is not security**: the
role is whatever the environment variable says, and anyone who can run atask can set it.

- [The role](#the-role) · [The deny list](#the-deny-list) · [Guard labels](#guard-labels)
- [What is refused when](#what-is-refused-when) · [What a refusal looks like](#what-a-refusal-looks-like)
- [No way around the label](#no-way-around-the-label) · [Checklist](#checklist)

## The role

```toml
[identity]
role_env     = "ATASK_ROLE"   # the variable that holds the role (default)
default_role = "human"        # the role when it is not set or empty (default)
```

The acting role is the value of the variable named by `role_env`, or `default_role`. Whatever starts a session
sets it: `ATASK_ROLE=worker <agent command>`. If your agents already have such a variable, name it in
`role_env` instead. `atask config show` prints the role a command would act as (`role:`).

- A role that has **no** `[policy.roles.<role>]` section may do everything, guard labels included. So the
  coordinator's role is usually simply not listed — and a misspelled role (`ATASK_ROLE=wroker`) has no limits
  either.
- Reading is never limited: `ls`, `show`, `config show`, `awaiting`, `counts`, `open-count`,
  `keep`. `init`, `backup` and `migrate` are not limited either.
- The role is also what is stored as the author of a comment.

## The deny list

```toml
[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]
ask  = "ask the lead (post a request)"     # optional: the hint shown on a refusal
```

There are nine operations; `"*"` denies all of them. An unknown name is a config error.

| Operation | Refuses |
|-----------|---------|
| `add` | `atask add` |
| `post` | `atask post` |
| `edit` | `atask edit` (any change, the status included) |
| `done` | `atask done`, and `atask edit -s done` |
| `cancel` | `atask cancel`, and `atask edit -s cancelled` |
| `reopen` | `atask reopen`, and `atask edit -s <open\|waiting\|review>` on an item that is `done` or `cancelled` |
| `comment` | `atask comment` |
| `keep-open` | `atask keep-open` (with a reason and with `--off`) |
| `report` | `atask report <n> <text>` and `--replace` (reading the report is never refused) |

`atask edit -s …` needs **both** permissions: `edit`, and the one of the command it stands for. So denying
`done` cannot be bypassed with `edit -s done`.

`post` and `add` are separate on purpose: a role denied `add` can still report with `post`.

## Guard labels

```toml
[policy]
guard_labels = ["feature"]      # one or more labels

[policy.roles.worker]
guarded = true                  # this role is bound by them
```

An item that carries a guard label is **protected** from every role with `guarded = true`:

- A guarded role may still **comment** on it, and may put it **in review**: `atask edit <n> -s review` with no
  other flag, while the item is not finished. That is how such a role says "I am done with this, please check".
- Everything else is refused for that role on that item: any other `edit`, `done`, `cancel` and `reopen`.
- A guarded role may neither **add** nor **remove** a guard label, on any item (`add -l`, `edit -l`,
  `edit --unlabel`), and cannot `post` with a preset whose name is a guard label.
- Items without a guard label are not affected: there, a guarded role is limited only by its `deny` list.
- Roles that are not `guarded` (and roles that are not listed) are not affected at all.
- `guarded = true` does nothing while `guard_labels` is empty.

The intended use: the coordinator puts the label on the items only it may close (feature requests, say); the
working sessions can create, change and close their own items freely, but on the labelled ones they can only
comment and ask for a check.

## What is refused when

The table was produced by running every cell, with this config:

```toml
[identity]
default_role = "lead"            # lead: not listed below → no limits

[policy]
guard_labels = ["feature"]

[policy.roles.designer]          # guarded, nothing denied
guarded = true

[policy.roles.worker]            # guarded, and may not add, cancel or reopen
deny    = ["add", "cancel", "reopen"]
guarded = true

[policy.roles.reporter]          # not guarded, but may only post, comment, keep-open and report
deny = ["add", "edit", "done", "cancel", "reopen"]
```

✓ = done. **deny** = refused by the role's deny list. **guard** = refused because of the guard label. Every
refusal exits with code 4 and writes nothing.

| Operation | Item **without** the guard label: lead | designer | worker | reporter | Item **with** the guard label: lead | designer | worker | reporter |
|---|---|---|---|---|---|---|---|---|
| `add` (no guard label among `-l`) | ✓ | ✓ | deny | deny | – | – | – | – |
| `add -l feature` | – | – | – | – | ✓ | guard | guard | deny |
| `post <name>` | ✓ | ✓ | ✓ | ✓ | – | – | – | – |
| `comment` (unfinished or finished item) | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `keep-open <reason>`, `keep-open --off` | ✓ | ✓ | ✓ | ✓ | – | – | – | – |
| `report <n> <text>` (add to the report) | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `report <n> --replace` | ✓ | ✓ | ✓ | ✓ | ✓ | guard | guard | ✓ |
| `edit --title`, `-b`, `-a`, `-p`, `--thread`, `-l other`, `--unlabel other` | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -s open`, `edit -s waiting` (unfinished item) | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -s review`, nothing else (unfinished item) | ✓ | ✓ | ✓ | deny | ✓ | **✓** | **✓** | deny |
| `edit -s review` with another flag (`-a lead`, `-l more` …) | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -l feature`, `edit --unlabel feature` | ✓ | guard | guard | deny | ✓ | guard | guard | deny |
| `done`, `edit -s done` | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `cancel` | ✓ | ✓ | deny | deny | ✓ | guard | deny | deny |
| `edit -s cancelled` | ✓ | ✓ | deny | deny | ✓ | guard | guard | deny |
| `reopen` (finished item) | ✓ | ✓ | deny | deny | ✓ | guard | deny | deny |
| `edit -s open`, `edit -s review` (finished item) | ✓ | ✓ | deny | deny | ✓ | guard | guard | deny |
| `edit --title` … (finished item) | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |

How to read it:

- **lead** (not listed) is never refused.
- **designer** (guarded only) is refused exactly on items with the label — except comments and "review alone" —
  and when touching the label itself.
- **worker** (guarded and a deny list) gets both: the designer's refusals, plus `add`, `cancel` and `reopen`
  everywhere.
- **reporter** (deny list only) is refused the same operations on every item; the label makes no difference.
- Where both limits apply, which of the two is reported depends on the order of the checks (next section); the
  result is a refusal either way.
- A refusal also covers commands that would have changed nothing: a guarded role running `done` on a labelled
  item that is already `done`, or `reopen` on one that is not finished, is refused too.

### The order of the checks

1. The arguments (exit code 1 when they are wrong).
2. Guard label among the labels to add or remove (`add -l`, `edit -l`, `edit --unlabel`, the preset name of
   `post`) → refused for a guarded role. This comes before the item is looked up, so it is reported even for a
   number that does not exist.
3. The deny list for the command's own operation (`add`, `post`, `edit`, `done`, `cancel`, `reopen`, `comment`, `report`,
   `keep-open`).
4. The item is read (exit code 2 when the number does not exist).
5. Guard label on the item → refused for a guarded role, unless the command is `comment`, `report` without `--replace`, or `edit -s review`
   alone on an unfinished item.
6. For `edit -s`: the deny list for `done`, `cancel` or `reopen`, when the status change amounts to one.

## What a refusal looks like

The message goes to stderr, nothing goes to stdout, nothing is written (the daily backup aside), and the exit
code is **4**.

By the deny list:

```console
$ ATASK_ROLE=worker atask add "Cannot connect to the test database" -l blocker
atask: role "worker" may not do add (policy.roles.worker.deny)
  hint: ask someone with role lead or designer to do it
$ echo $?
4
```

By the guard label on the item:

```console
$ ATASK_ROLE=worker atask done 13 -m "implemented; PR #7"
atask: role "worker" may not done item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
$ ATASK_ROLE=worker atask edit 13 -s review -a lead
atask: role "worker" may not edit item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
```

By touching the guard label:

```console
$ ATASK_ROLE=worker atask edit 13 --unlabel feature
atask: role "worker" may not add or remove the label "feature" (policy.guard_labels)
  hint: ask a role that is not guarded to add or remove the label
```

The hint line is, in this order:

1. the role's `ask` text, when it has one (for every kind of refusal):

   ```console
   $ ATASK_ROLE=designer atask done 13
   atask: role "designer" may not done item 13: it has the label "feature" (policy.guard_labels)
     hint: ask the lead: comment on the item and set it to review
   ```

2. otherwise, for the deny list: `ask someone with role <a> or <b> to do it` — the default role and the listed
   roles whose deny list allows the operation (guard labels are not taken into account here) — or
   `no configured role may do this; change [policy] in config.toml`;
3. otherwise, for a guard label: the two fixed hints shown above.

What a session should do when refused: not look for a way around, but do what the hint says — comment on the
item, set it to review, or ask the coordinator with `atask post request …`.

## No way around the label

A guarded role cannot get at a protected item sideways:

| Attempt | Result |
|---------|--------|
| Take the label off, then close the item (`edit --unlabel feature`) | Refused: a guarded role may not remove a guard label |
| Close it through the status (`edit -s done`, `edit -s cancelled`) | Refused: on a protected item only `-s review` alone is allowed |
| Slip another change in with the review (`edit -s review -a me`, `-s review --unlabel …`) | Refused: the review exception holds only when `-s review` is the only flag |
| "Review" a finished item to bring it back (`edit -s review` on a `done` item) | Refused: the exception holds only for unfinished items |
| Put the label on other items to block others, or create an item that already has it (`edit -l feature`, `add -l feature`) | Refused: a guarded role may not add a guard label |

```console
$ ATASK_ROLE=designer atask add "Export as CSV" -l feature
atask: role "designer" may not add or remove the label "feature" (policy.guard_labels)
  hint: ask the lead: comment on the item and set it to review
$ ATASK_ROLE=designer atask edit 13 -s review          # item 13 is done
atask: role "designer" may not edit item 13: it has the label "feature" (policy.guard_labels)
  hint: ask the lead: comment on the item and set it to review
```

What a guarded role *can* do with a protected item, and the coordinator's side of it:

```console
$ ATASK_ROLE=worker atask comment 13 "implemented; PR #7"
13
$ ATASK_ROLE=worker atask edit 13 -s review
13
$ atask ls -s review -l feature
atask-13      [review] Export as CSV +feature @lead
$ atask done 13 -m "checked; it is merged"
13
```

What remains open, because this is not a security boundary: changing the role variable, editing `config.toml`,
or writing to the database file directly. Keep those out of the agents' permissions by other means if it
matters.

## Checklist

When setting this up:

1. Decide how sessions get their role (`role_env`) and what a session without the variable is
   (`default_role`). Give the default to whoever sits at a plain shell.
2. List only the roles that are limited. Leave the coordinator's role unlisted.
3. Write `ask` for each limited role: it is what an agent reads when it is refused.
4. Run `atask config show` and check the `[policy]` part of what it prints: unknown sections and keys in the
   file are ignored with a warning on stderr ([mistakes in the file](configuration.md#mistakes-in-the-file)).
5. As each role, try one command that must be refused and check for exit code 4:
   `ATASK_ROLE=worker atask done <n>; echo $?`.
