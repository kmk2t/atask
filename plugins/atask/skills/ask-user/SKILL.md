---
name: ask-user
description: Coordinator sessions. Collect everything that waits for the human (items assigned to the human, and questions and blockers you passed on), ask the human in batches of four with AskUserQuestion, and write each answer back to atask. Use when the user comes back, when /atask:inbox finds something only the human can decide, or when the user says "ask me what is pending".
allowed-tools: Bash, Read, AskUserQuestion
---

# ask-user

The human's assignee name is in the session context ("the human"). If it is missing, read `user` from your role file.

## 1. Collect

```bash
atask ls -s waiting,review,open -a <the human> --format tsv
```

Also take the `question` and `blocker` items in `waiting` that are assigned to you and that you have decided only the human can answer (hand them over first: `atask edit <n> -a <the human>`). Read each with `atask show <n>`.

Before asking, look for stale ones: an item whose thread has moved on (newer items, a done report, a merged PR) may no longer need an answer. Say so to the user and offer to cancel it (`atask cancel <n> -m '<reason>'`) instead of asking.

## 2. Ask

Use AskUserQuestion with up to **4 questions per call**. Group the questions of one thread together.

- **Ask by content, not by number.** In the question and in every option description, say in plain words what the work is for and what happens if the human picks or closes it. Put the ticket number last, in parentheses, as a pointer: "The blog publishing steps look finished. Close the item? (atask-2335)". Never ask "atask-2335 P5 deploy" with a number and a short title only. The human does not remember numbers. Write an atask item number as `atask-2335`, never `#2335`, which the human takes for a GitHub pull request or issue.
- **Split by relation.** Items of the same repo, series or goal go in one question; unrelated items never share a multi-select. Do the same for stale items: one question per group. If that is more than four questions, ask in several rounds.
- Keep the answer mappable: each question names the items (numbers in parentheses) it covers, so you can write the answer back to each one.
- Make each question stand alone: the human may see only the dialog. Say what the work is about, which thread it belongs to, and what depends on the answer.
- In a coordinator session the plugin enforces the first two rules with a PreToolUse hook on AskUserQuestion (`atask-agent ask-guard`). It denies a question or label that starts with a ticket number, a number-and-title-only description, and a multi-select that mixes repos or tags, and the reason says how to rewrite. Rewrite and ask again. The plugin option `ask_format_guard` turns the hook off.
- Put your recommended answer first, labeled "(Recommended)". The user can always type another answer.
- Ask only what is the human's to decide (what and why). Do not ask about how.

Repeat until every collected item is asked.

## 3. Write the answers back

For each answered item, close it with the answer in the note:

```bash
atask done <n> -m 'answer: <the answer in the human's words>'
```

- Keep the human's words; add what they imply for the worker only when it is needed to act on the answer.
- Items the human did not answer (skipped, "later"): leave them as they are, still assigned to the human. Do not guess.
- The worker that asked reads the note from atask (it is waiting with `atask-agent wait <n>` or sees it at its next session start).

Finish with a short list: answered (number, answer), still open (number, why).
