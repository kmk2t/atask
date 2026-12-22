# Changelog

The plugin has no version number. `.claude-plugin/plugin.json` has no `version`, so the commit of `main` is the version and every commit that changes the plugin is an update. The repository's git tags (`vX.Y.Z`) belong to the atask CLI; the plugin is not tagged. The headings below are the numbers the plugin had before that.

## Unreleased

- A denial of the outbound guard names the rule of each hit and shows the part of the text around it, and is recorded as one JSON line in `claude-hooks/denials.jsonl` under the state directory when that directory exists (or in `HOOK_DENY_LOG`).
- The outbound guard reads words that must never go out, such as personal names, from a local file named by `[outbound] always_words_file` in the atask config (one word per line; blank lines and lines starting with `#` are left out). They are refused in everything the guard checks (pull requests, issues, comments, commit messages, `git push`, `curl`, `mcp__` tools, web searches, artifacts), in every repository including those in `exempt_repos`, ignoring ASCII case and reading full-width ASCII as ASCII. The refusal names the line of the file, not the word. Without the setting or the file nothing changes. `atask report` checks reports against the same file. Needs an atask that knows `always_words_file`.
- `/atask:setup` (`atask-agent setup-render`) writes `[assignees]` into config.toml: the human's name (`--user`) as a person, and the coordinator's name, `worker` and `designer` (team only) as agents, each with a one-line description. atask then refuses other names in `add -a` and `edit -a`. `--coordinator` must differ from `--user`, `worker` and `designer`, and `--user` from `worker` and `designer`. The role files keep `user` in their front matter (`/atask:ask-user` reads it). Needs an atask that knows `[assignees]`.
- The coordinator role says the assignee is whoever has the turn now (items that just sit there have none) and points to `atask board`; `/atask:inbox` answers questions about progress from `atask board`. Needs an atask that knows `atask board`.

- Tickets are no longer held together by a series label: each ticket names the item the design was asked for on a `part of: atask-<n>` line, and `atask ls --grep 'part of: atask-<n>' --all` lists them. The `tickets` skill and the designer and coordinator roles say so; tickets are labelled like other items (usually the repository). The `[labels]` example of `solo.toml` and `team.toml` uses a `repo` group instead of `series`.

- Sessions write what they did into the report of the item they were given (`atask report <n>`) before posting `done`, in words that can go outside as they are, and name it in `done` (`report: atask-<n>`): the `report` skill and the worker and designer roles say so; the coordinator role checks it and starts outside background from it. Needs an atask that knows `atask report` (schema version 7).

- `outbound-guard` also stops atask item numbers that `git commit` or `git push` adds to files, in every repository including `[outbound] exempt_repos`. It counts item numbers on added and removed lines, so lines already in the repository and edited or moved lines never stop a commit. `git commit` is checked against the index (and the working tree with `-a`, paths or an earlier `git add` in the same command), `git push` against the non-merge commits no remote has. Placeholders without digits (`atask-<n>`), lines with `outbound-guard: allow` and files with the git attribute `outbound-guard=allow` are let through. Only item numbers are looked for in files.
- Item numbers are no longer found in `owner/atask#N` (a GitHub reference) or before `.` and a letter or digit (`atask 0.x`, `atask-20260102.db`); before, only `.` and a digit was left out.
- Tickets no longer use the `ready` label: a ticket that waits for another one is registered with `-s blocked` and opened with `atask edit <n> -s open`; the open tickets of a series may start. The `tickets` skill and the designer and coordinator roles say so, and register the series first with `atask labels add series <name> -d '…'` when the config has `[labels]`. `solo.toml` and `team.toml` add `[status.backlog]` and `[status.blocked]` (parked) and a commented `[labels]` example. Needs an atask that knows `[status]` and `[labels]`.
- A PreToolUse hook (`atask-agent outbound-guard`) for every session keeps local work information out of text sent to GitHub or another outside service: `gh`, `git commit`/`push`/`tag`, `curl` and the like (not to localhost), task tracker and chat CLIs, `npm publish`, every `mcp__` tool, `WebFetch`, `WebSearch` and artifacts. It denies atask item numbers, `#N` (4 or 5 digits) that is not an issue or pull request of the target repository, the session's composite thread name, the report labels and the words and patterns of `[outbound]` in the atask config, and says how to rewrite. New plugin option `outbound_guard` (default on). Needs an atask that knows `[outbound]`.
- `json_flatten` (the JSON reader of `ask-guard`) moved to `lib/common.sh`; it can keep newlines and reads `<`, `>`, `&` and `'`.

- `version` is gone from `plugin.json`; `atask-agent version` prints the commit (from a checkout) or the name of the install directory (an installed copy, which Claude Code names after the commit).
- `make plugin-validate` no longer uses `--strict`, which warns that `plugin.json` has no version.
- Item numbers are written `atask-12` instead of `#12`, so they are not taken for GitHub pull requests or issues: `atask-agent wait` (`atask-12 [done] …` and the timeout message), `atask-agent watch` (`new: atask-12 …`), the handoff headings in the session context, and the examples in the skills and role templates. `atask-agent wait` takes `atask-12`, `12` or `#12`.
- The `AskUserQuestion` hook (`ask-guard`) treats `atask-123` (in any case, also as `[atask-123]` or `【atask-123】`) as a ticket reference like `#123`; a bracketed `[atask-123]` is not taken for a repo tag. The fix it suggests puts the number last as `(atask-1234)`.
- The tests never touch the real atask database: the harness points `ATASK_DB` at each test's own directory and clears `ATASK_THREAD` and `ATASK_ROLE`. Before, `make plugin-test-integration` run from a session with `ATASK_DB` set wrote a `merge` request into that database.

## 0.2.0

- A PreToolUse hook on `AskUserQuestion` (`atask-agent ask-guard`) for coordinator sessions: it denies a question or option label that starts with a ticket reference (`#123`, `repo#123`), a question or description that is only a ticket number and a short title, and a multi-select that mixes `[repo]` tags or `repo#N` references. The reason says how to rewrite. It checks shapes, not wording. New plugin option `ask_format_guard` (default on) turns it off.
- `/atask:ask-user` and the default coordinator role: ask by content (what the work is for, what happens if the human picks or closes it), put the ticket number last in parentheses, and ask unrelated items in separate questions.

## 0.1.0

First version.

- A SessionStart hook (startup, resume, clear, compact) runs `atask-agent context`, which adds the session's role, kind, thread and role instructions to its context.
- Role instructions come from `.atask/roles/<role>.md` in the atask workspace, or the plugin's defaults for `coordinator`, `worker` and `designer`.
- When atask gives no thread, the git worktree name (or the directory name) is used and exported for the session's Bash commands.
- When atask is missing or not set up, the session starts normally with one line of advice.
- `/atask:setup`: asks for the layout (solo or team), guard labels, assignee names and the default role, then writes `.atask/config.toml` and `.atask/roles/*.md`. Existing files are shown as a diff and never overwritten without confirmation. Optionally adds `Bash(atask *)` and `Bash(atask-agent *)` to the project's `.claude/settings.json`.
- `atask-agent setup-render`: builds the config and role files from `templates/config/{solo,team}.toml` and `templates/roles`.
- Skills `/atask:inbox` (collect, order and answer what waits for the coordinator) and `/atask:ask-user` (ask the human in batches of four with AskUserQuestion and write the answers back).
- `atask-agent watch [--timeout <seconds>]`: wait until a new waiting or review item appears, print it, exit (3 on timeout).
- A UserPromptSubmit hook runs `atask-agent inbox-hint`: in a coordinator session, one line with the number of items waiting for it (turn off with the `inbox_hint` option). Other roles get no output.
- Skills `report` (how to write the six kinds of `atask post` and wait for the answer) and `tickets` (write ticket files and register them with `atask add`).
- `atask-agent wait <n> [--timeout <seconds>]` waits until an item is no longer `waiting` or `review`, then prints its state and last comment. Exit code 0 when answered, 5 on timeout.
- Skill `/atask:handoff` writes a handoff note for the next session (`atask post handoff`, or `atask add -l handoff` when the config has no `handoff` preset). `atask-agent context` prints the thread's open handoffs at session start (a coordinator also reads thread `coordinator`) and tells the session to close them.
- A Stop hook for worker and designer sessions blocks once when the session wrote no `done`, `blocker`, `question`, `request` or `handoff`. `stop_guard = false` turns it off.
- Needs atask from the same commit (the first public release or later), `bash` and `git`. macOS and Linux only.
