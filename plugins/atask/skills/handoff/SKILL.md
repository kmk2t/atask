---
name: handoff
description: Write a handoff note for the next session in this thread (state, next steps, unsent instructions, open questions for the human, related item numbers) with atask post handoff. Use when you are about to end or hand over the session, run low on context, or the user says "handoff".
---

# Hand over to the next session

A handoff is a note for whoever starts the next session in the same atask thread. It is an item labelled `handoff`
that stays open until that session reads it. At the next session start, `atask-agent context` prints the open
handoffs of the thread and tells the session to close them.

## Write the note

Write it so that a session with no memory of this one can continue. Put these in the body:

1. **State**: what is done and what is half done (branch, files, PR number, commands that were running).
2. **Next**: the next steps, in order.
3. **Unsent instructions**: instructions you meant to send to another session or the coordinator and did not.
4. **For the human**: what only the human can decide.
5. **Related items**: atask item numbers, written `atask-12` (not `#12`, which reads as a GitHub pull request), and links.

Keep secrets and full home paths out of it.

```
atask post handoff '<one-line title>' --body-file - <<'EOF2'
State: ...
Next: 1) ... 2) ...
Unsent: ...
For the human: ...
Related: atask-12, atask-15
EOF2
```

`post` prints the item's number. Say it in your last message.

- Your thread is `ATASK_THREAD` (or the thread named at session start). If it is not set, pass `--thread '<thread>'`.
- A **coordinator** writes to the thread `coordinator`: add `--thread coordinator`. The next coordinator session reads that
  thread at start, whatever its own thread is.

## When there is no `handoff` preset

If `atask post handoff` fails because the config has no `handoff` entry in `[post]` (a config from before the
plugin), write the same item with `atask add`:

```
atask add '<one-line title>' -l handoff --thread '<thread>' --body-file -
```

Add `-a '<your assignee name>'` when your role has one. Later, `/atask:setup` adds the preset to the config.

## When you receive a handoff

The context at session start lists the open handoffs. Read them, continue the work, and close each one you read:

```
atask done <n> -m 'handoff を受け取った'
```

Do not close a handoff you did not read. If you cannot do what it asks, say why with `atask comment <n> '…'` and report a
`blocker` or `question` (see `/atask:report`).
