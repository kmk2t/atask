---
name: inbox
description: Coordinator sessions. Read the reports and requests waiting for you in atask (requests, blockers, questions, decisions, done reports), answer what you can by your role file's rules, pass what only the human can decide to /atask:ask-user, and close what you have checked. Use when the user asks "inbox", "anything waiting?", "progress?", when the prompt hint says items are waiting, or after `atask-agent watch` ends.
allowed-tools: Bash, Read
---

# inbox

Your assignee name and the human's name are in the session context ("your assignee name", "the human"). If they are missing, read `assignee` and `user` from your role file (`atask config show` prints the workspace; the file is `<workspace>/roles/<role>.md`).

## 1. Collect

```bash
atask ls -s waiting,review -a <your assignee> --format tsv
```

Columns: `id status priority title assignee labels thread created_at updated_at closed_at`. The post kind (request, blocker, question, decision, done) is among the labels. Skip items that have the label `seen`. For each remaining item read the whole thing with `atask show <n>` (the body and the comments).

Order them: **request → blocker → question → decision → done**. Show the user a short list first (atask-<number>, thread, kind, title), then go through it in that order.

## 2. Handle each kind

- **request** (a worker asks for approval of an operation): decide by the approval rules in your role file. Never widen what was asked.
  - approve: `atask done <n> -m 'approved: <what exactly is approved>'`
  - reject: `atask done <n> -m 'rejected: <reason, and what to do instead>'`
  - unsure, or the rules say the human must decide: treat it like a question (below).
  The requester finds your note when its item is no longer waiting (`atask-agent wait <n>`).
- **question** / **blocker** that you can answer from the design, the code or the rules: `atask done <n> -m 'answer: …'` (a blocker: say what to do or what you changed).
- **question** / **blocker** that only the human can decide: `atask edit <n> -a <the human>` and run `/atask:ask-user`. Do not decide for the human.
- **decision** (a worker made a provisional call): read it. If it is fine, mark it seen: `atask edit <n> -l seen`. If not, answer in a comment: `atask comment <n> '<what to change>'`, and keep it unseen until the worker reacts.
- **done** (a worker reports finished work): check the result before closing. Open the files, the PR or the commit it names; run the check it says it ran if that is cheap. Then `atask done <n> -m 'checked: <what you checked>'`. If something is missing: `atask comment <n> '<what is missing>'` and `atask edit <n> -s open -a <worker>`.

Items with a guarded label may be changeable only by your role; if atask refuses, say so and move on.

## 3. Report

Finish with what you closed, what you sent to the human, and what is still open. Items sent to the human are answered by `/atask:ask-user`.

When the user asks for progress ("progress?", "what is everyone doing?"), answer from `atask board`: it puts the unfinished items under whose turn they are (waiting for people, waiting for an answer or a check, in progress), by assignee, and counts the open items nobody has and the parked ones. `atask board --format json` is the same for reading in full.
