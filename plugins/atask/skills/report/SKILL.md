---
name: report
description: Report to your coordinator with atask post (start, decision, question, request, blocker, done) and wait for the answer. Use when you start work, decide something yourself, need an answer or an approval, are stuck, or have finished.
---

# Report with `atask post`

Worker and designer sessions never ask the human directly and never sit waiting on a prompt. You write to the
atask thread of your session and your coordinator answers there. Your thread and role were given at session
start. If `ATASK_THREAD` is not set, pass `--thread '<thread>'` to every `atask post`.

`atask post <kind> '<title>' [-b <text> | --body-file <path|->]` creates an item and prints its number. Write
the title as one short line and put the details in the body (`--body-file -` reads standard input).

## The six kinds

| Kind | When | Needs an answer |
|------|------|-----------------|
| `start` | You begin a task. Title: the task name. | no |
| `decision` | You were unsure and chose a default. Write it so that "OK" accepts it: what you chose, the alternative, why. | no |
| `question` | Only the human can decide it (what and why, never how). | yes |
| `request` | You need approval for an operation (create a PR, merge, ...). Say exactly what you will run. | yes |
| `blocker` | You cannot continue. | yes |
| `done` | You finished. Say what you made: paths, PR number, commit; and `report: atask-<n>` after [writing the report](#write-the-report-before-done). | review |

### question

Number the questions when you have several, and give a recommended answer for each so that the reply can be
one word:

```
atask post question 'Q1: password reset in the first version?' -b 'Recommended: no, next version.
Why: it needs mail delivery, which is not set up.'
```

Decide how to do things yourself and record it as a `decision`. Ask only what is a matter of what or why.

### blocker

Always write four things:

```
atask post blocker 'Cannot push to the protected branch' --body-file - <<'EOF'
Want to do: push the fix to the release branch.
Command: git push origin release
Reason: the branch is protected and the push was refused.
Impact: the fix is not released; the other tasks are not affected.
EOF
```

After a blocker, move to other work that does not depend on it. If there is none, finish your turn.

### request

```
atask post request 'Create the PR' -b 'Will run: gh pr create --draft. Branch: feature/login. CI passed.'
```

Do the operation only after the answer allows it, and only what the answer allows.

## Wait for the answer

`post` prints the item's number `n`. The answer is the comment on the item when the coordinator closes it.
Do not poll. Start the wait in the background with the Bash tool's `run_in_background` and keep working:

```
atask-agent wait <n> [--timeout <seconds>]
```

It returns when item `n` is no longer `waiting` or `review`, and prints the state and the last comment, for
example:

```
atask-12 [done] Create the PR
-- lead, 2026-11-30T19:32:39+09:00
Approved: create the PR.
```

Claude Code wakes you when the background command ends. Read the answer and go on. Exit code 0 means an answer
came, 5 means `--timeout` passed without one (post a `blocker` or wait again), 2 means there is no such item.

Read other answers any time with `atask show <n>`.

## Write the report before `done`

The `done` post is for your coordinator: it may name item numbers, local paths and warnings. What you did also
goes, in words that can go outside as they are, into the **report** of the item you were given (the ticket or
the request; its number is in your instructions). People read it later to see what the item came to, and paste
it as the background of a GitHub pull request or issue.

```
atask report <n> --body-file - <<'EOF'
## 2026-12-11 Login form
- PR: https://github.com/example/web/pull/19
- Found: sessions last 30 days; renewing rotates the refresh token.
EOF
```

- It is added to the end of the report (others may have written before you). `atask report <n>` shows it.
- Write pull requests, issues, releases and runs as URLs. atask refuses (exit code 1) item numbers, `#19`, thread
  names, report labels such as `[done]`, and the local words of its config; nothing is written then. Rewrite the
  text as the message says; do not work around the check. What only this workspace needs goes in a comment.
- Then post `done` with a line `report: atask-<n>`. When you were given no item, say so in `done` instead.

## Before you end

End every task with `done` (or a `blocker` / `question` / `request` if you stopped early). A Stop hook blocks the
session once when no report was written in it.
