---
name: setup
description: Set up atask for this project. Asks for the layout (solo or team), the guard labels, the assignee names and the default role, then writes .atask/config.toml and .atask/roles/*.md. Run it once per project, and again to change the setup.
disable-model-invocation: true
allowed-tools: Bash(atask *) Bash(atask-agent *) Bash(diff *) Bash(test *)
---

# /atask:setup

Set up atask for the current project: the config (`.atask/config.toml`) and one instruction file per role (`.atask/roles/<role>.md`). The files are built by `atask-agent setup-render`; do not write them by hand.

## 1. Look at what is there

- Run `atask config show` in the project directory. If it fails because there is no workspace, run `atask init` (creates `.atask/` here). If the atask CLI is not installed, tell the user to install it and stop.
- If `.atask/config.toml` or `.atask/roles/*.md` already exist, read them. They may have been edited by hand, so keep their values as the defaults for the questions below.

## 2. Ask (AskUserQuestion, all in one call)

1. **Layout**: `solo` (a coordinator and workers) or `team` (a coordinator, designers and workers).
2. **Guard labels**: items with this label can only be changed and closed by the coordinator; workers and designers may comment and put them in review. Default `feature`. Offer "none" too. Labels given as "Other" text are used as typed (comma-separated for several).
3. **Names**: the coordinator's assignee name (default `lead`) and the human's assignee name (default `user`). Use "Other" for a name in another language.
4. **Default role**: the role of a session started without `ATASK_ROLE` (default `coordinator`, so the person who simply runs `claude` is the coordinator). Offer `worker` too (and `designer` for team).

Names must not contain quotes, `#`, commas, backslashes or edge spaces; if the user types one, ask again.

## 3. Render, and show the diff first

Render into the `.atask` directory. This never overwrites a file that exists and differs:

```bash
atask-agent setup-render --kind <solo|team> --out .atask \
  --coordinator '<name>' --user '<name>' --default-role <role> \
  --guard-label <label>        # once per label; leave out for none
```

- Exit 0: written (or already up to date). Go to step 4.
- Exit 3: a file differs. The unified diff is printed and **nothing was written**. Show the diff to the user and ask (AskUserQuestion): overwrite everything, keep their role files (`--no-roles`, config only), or stop. Run again with `--overwrite` or `--no-roles` only after they answer. Never add `--overwrite` on your own.
- Another exit code: show the message and fix the answer it points at.

## 4. Check

- `atask config show` must succeed. Show the user the role, `[post]` and guard labels.
- Tell the user how to start sessions: `ATASK_ROLE=worker ATASK_THREAD=<project>__<task> claude`. Role instructions load at session start, so running sessions need a restart. The role files are theirs to edit.
- For a guard label, a worker that runs `atask done <n>` on a labelled item gets exit code 4 (see `atask config show`).

## 5. Permission rules (ask, then add)

Ask whether to add `Bash(atask *)` and `Bash(atask-agent *)` to `permissions.allow` in this project's `.claude/settings.json` (so the agents are not prompted for every atask call). If yes: read the file if it exists, add only the missing rules, and keep everything else. If no, change nothing.
