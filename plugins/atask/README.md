# atask plugin for Claude Code

A Claude Code plugin for task management across agent sessions, backed by the [atask](../../README.md) CLI in this repository.

You run several Claude Code sessions — one coordinator and some workers or designers. Each session gets the instructions for its role when it starts, reports through atask (start, decision, question, request, blocker, done), and the coordinator answers. Everything stays in atask, so it does not matter how the sessions were started.

What the plugin does: adds the role instructions and the thread to every session at start; `/atask:setup` writes the config and role files; skills for reporting, waiting for an answer, the coordinator's inbox and handoffs between sessions; a Stop hook for workers and designers. What it does not do: start sessions (see [What this is not](#what-this-is-not)).

[日本語](#日本語)

> The plugin has no version number of its own: its version is the commit of this repository. Changes are in [CHANGELOG.md](CHANGELOG.md).

## What you need

- atask on `PATH`, built from the same commit as the plugin (`go install github.com/kmk2t/atask/cmd/atask@main` when the plugin comes from `main`), and a workspace (`atask init` in your project)
- `bash` and `git`
- macOS or Linux. Windows is not supported.

## Install

```bash
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

`claude plugin install` ends with a line like "3 userConfig options not yet set". That is fine: all options (see [Options](#options)) behave as on until you change them. To set them, run `/plugin configure atask@atask` in a session, or pass `--config KEY=VALUE` to `claude plugin install`.

To try a local checkout without installing: `claude --plugin-dir plugins/atask` (from the repository root).

### Updates

The repository is public, so adding the marketplace needs no git credentials or token. Automatic updates of a marketplace that is not the official one are off by default (turn them on in `/plugin`, Marketplaces tab); otherwise update by hand with `claude plugin marketplace update atask`. Update atask itself at the same time (`go install github.com/kmk2t/atask/cmd/atask@latest`).

Pull requests from outside contributors are not accepted; see [CONTRIBUTING.md](../../CONTRIBUTING.md).

## Set up a project

In the project, start `claude` and run `/atask:setup` once (it runs `atask init` if there is no workspace yet). It asks for the layout (solo: coordinator and workers; team: also designers), the guard labels, the assignee names and the default role, then writes `.atask/config.toml` and `.atask/roles/*.md`. A file that already exists and differs is shown as a diff and is never overwritten without your answer. It can also add `Bash(atask *)` and `Bash(atask-agent *)` to `.claude/settings.json` so sessions are not asked about every atask call. Edit the role files freely; they are yours. Role instructions load at session start, so restart running sessions after a change.

## Use it, by role

| Role | At session start | What you do |
|------|------------------|-------------|
| coordinator | role instructions, plus the number of items waiting for it on every prompt | `/atask:inbox` to go through what waits (approve or reject requests, answer, check `done`); `/atask:ask-user` to ask you what only a human can decide; `atask-agent watch` (in the background) to be told when something new arrives; `/atask:tickets` to write work items |
| worker | role instructions and its open handoffs | `/atask:report` (the kinds of `atask post`); `atask-agent wait <n>` after a question or request; `/atask:handoff` before the session ends |
| designer | the same as a worker | the same as a worker, plus `/atask:tickets` for the tickets it designs |

A round looks like this: the worker runs `atask post start`, later `atask post request 'Create the PR'` and `atask-agent wait <n>`. The coordinator sees the request in `/atask:inbox`, approves it (`atask done <n> -m 'approved'`), and the worker's wait ends with that note. At the end the worker posts `done`; if the work goes on in another session it runs `/atask:handoff`, and the next session in the same thread sees the note at start.

## How it works

When a session starts (also on resume, `/clear` and compaction), the plugin runs `atask-agent context` and adds this to the session's context:

- whether atask is usable (if not, one line on how to fix it — the session still starts normally)
- the role and its kind (`coordinator`, `worker` or `designer`)
- the thread this session posts to
- the instructions for the role

### Roles

The role comes from atask's `[identity]` settings: the environment variable named by `role_env` (default `ATASK_ROLE`), else `default_role`.

The instructions come from the role file `.atask/roles/<role>.md` in your atask workspace:

```markdown
---
kind: worker            # coordinator / worker / designer
assignee: worker        # the name this role is called by as an assignee
coordinator: lead       # who receives this role's reports (worker and designer)
user: user              # the human's assignee name
---
(instructions for sessions with this role; keep it well under 10,000 characters)
```

If there is no role file, a role named `coordinator`, `worker` or `designer` gets the plugin's default ([templates/roles](templates/roles)). Any other role gets only a note that its role file is missing; the plugin does not guess a kind.

`/atask:setup` also writes the same names into `[assignees]` of config.toml: the human's name as a person, the coordinator's name, `worker` and `designer` (team only) as agents. atask then refuses other assignee names in `atask add -a` and `atask edit -a`, `atask board` shows the human's items first, and `atask web` opens on the Board. Add a name there when you need one (`atask assignees` lists them).

### Threads

One piece of work is one thread. The thread is atask's own answer (the `[thread] env` variable, default `ATASK_THREAD`, or a `[[thread.rules]]` entry). If neither gives one, the plugin uses the git worktree's directory name (or the current directory's name) and exports it for the session's Bash commands, so `atask post start x` works anywhere.

### The coordinator's inbox

- `/atask:inbox` lists the `waiting` and `review` items assigned to the coordinator (request → blocker → question → decision → done), approves or rejects requests by the rules in the role file, answers what it can, and checks `done` reports before closing them. Answers go into the note of `atask done <n> -m '…'`, where the asking session reads them.
- `/atask:ask-user` collects what only the human can decide and asks it with AskUserQuestion, four questions at a time, then writes each answer back to the item.
- `atask-agent watch [--timeout <seconds>]` waits (run it in the background) until a new waiting or review item appears, prints `new: atask-<n> <thread> <kind> <title>`, and exits (3 on timeout). `ATASK_AGENT_POLL` sets the polling interval in seconds (default 3).
- On every prompt in a coordinator session, a one-line hint tells how many items wait for it. The plugin option `inbox_hint` turns it off. Other roles get nothing.

### Reporting and waiting

- `/atask:report` shows how to write each kind of `atask post` (start, decision, question, request, blocker, done). `/atask:tickets` writes ticket files and registers them with `atask add` (the series first with `atask labels add series …` when the config has `[labels]`; a ticket that waits for another one gets `-s blocked` instead of a `ready` label).
- `atask-agent wait <n> [--timeout <seconds>]` waits until item `<n>` (`atask-12` or `12`) is no longer `waiting` or in `review`, then prints its state and last comment. Exit code 0: answered, 5: timed out.
- A PreToolUse hook on AskUserQuestion in coordinator sessions denies a question that starts with a ticket number, one whose description is only a number and a short title, and a multi-select that mixes repos or tags; the reason says how to rewrite it (explain the work in plain words, number last in parentheses, one question per related group). It checks shapes, not wording, so it works in any language. The plugin option `ask_format_guard` turns it off.
- A PreToolUse hook in every session keeps local work information out of text that goes to GitHub or another outside service: issues, pull requests, comments, releases and commit messages (`gh`, `git commit`, `git push`), `curl` and the like (not to localhost), task tracker and chat CLIs, `npm publish`, every `mcp__` tool, `WebFetch`, `WebSearch` and published artifacts. It denies atask item numbers (`atask-12`, `atask #12`), `#N` (4 or 5 digits) that is not an issue or pull request of the target repository (asked with `gh api`; outside GitHub any such `#N`), this session's thread name when it is a composite name such as `repo__task`, the report labels (`[done]` …) and the words and patterns of `[outbound]` in the atask config, and says what it found and how to rewrite it. Local paths in a command (`cd`, `--body-file`) and local reads (`git log`, `atask`, files) are not checked. `[outbound] exempt_repos` lists repositories about this workflow, where only item numbers are checked; `[outbound] skip_tools` lists tools to leave alone. The plugin option `outbound_guard` turns it off.
  - A denial names each rule that was hit (`[item]`, `[ref]`, `[word]` …) and shows the part of the text around the hit (not for a line that holds a word of `always_words_file`). If the directory `claude-hooks` exists under `$XDG_STATE_HOME` (else `~/.local/state`), or `HOOK_DENY_LOG` names a file, each denial of the Claude Code hook is also added there as one JSON line (`ts`, `hook` = `atask-outbound-guard`, `decision`, `rule`, `agent`, `role`, `session`, `cwd`, `tool`, `subject`, `reason`; the home directory is written `~` and common secret forms are hidden; past 1 MiB the file is moved to `.1`). The plugin never creates that directory.
  - The same hook stops atask item numbers that a `git commit` or `git push` adds to files (documents, code comments, settings), in every repository including the exempt ones: the items exist only on your machine, so a repository that refers to them points nowhere. It compares added and removed lines, so lines already in the repository never stop a commit, and editing or moving a line that has a number is fine. `git commit` is checked against what it takes (the index; with `-a`, paths or a `git add` earlier in the same command, the working tree too), `git push` against the commits that no remote has (merges left out), so a fix committed on top is enough. To write the form as an example, use a placeholder without digits (`atask-<n>`), put `outbound-guard: allow` on the line, or give the file the git attribute `outbound-guard=allow` in `.gitattributes` (test data, sample output). `owner/atask#N` (a GitHub reference) and versions or file names such as `atask 0.x` and `atask-20260102.db` are not item numbers. Other kinds (thread names, report labels, `[outbound]` words) are not looked for in files.
  - Words that must never go out, such as personal names, go in a local file named by `[outbound] always_words_file` in the atask config (one word per line; the list itself stays out of the config). The hook refuses them in everything it checks, in every repository including the exempt ones, ignoring ASCII case and reading full-width ASCII as ASCII. The refusal names the line of the file, never the word. Without the file nothing changes. See [configuration](../../docs/en/configuration.md#outbound).
- A Stop hook for workers and designers blocks once when the session wrote no `done`, `blocker`, `question`, `request` or `handoff`. The plugin option `stop_guard` turns it off.

### Handoff between sessions

- `/atask:handoff` writes a note for the next session in the same thread (state, next steps, unsent instructions, questions for the human, related item numbers) as an open item labelled `handoff`. A coordinator writes to the thread `coordinator`.
- At session start, `atask-agent context` prints the thread's open `handoff` items (a coordinator also reads the thread `coordinator`) and tells the session to close each one it read with `atask done <n> -m 'handoff を受け取った'`.
- A config without the `handoff` entry in `[post]` still works: the skill falls back to `atask add -l handoff --thread <thread>`.
- The Stop hook counts a `handoff` as a report.

### Starting sessions

The plugin does not start sessions. Whatever starts them (you, a terminal multiplexer, a script) passes the role and the thread as environment variables:

```bash
ATASK_ROLE=worker ATASK_THREAD=web__login claude
```

`ATASK_ROLE` and `ATASK_THREAD` are the defaults; the names come from `[identity] role_env` and `[thread] env` in atask's config. A session started without a role gets `default_role` (which `/atask:setup` sets, by default `coordinator`).

## Options

Set when the plugin is enabled (`/plugin`); all default to on.

| Option | Meaning |
|--------|---------|
| `inbox_hint` | Coordinator sessions: one line with the number of items waiting for you on every prompt |
| `stop_guard` | Worker and designer sessions: stop once when the session ends without a report |
| `ask_format_guard` | Coordinator sessions: deny an AskUserQuestion that asks by ticket number only or mixes unrelated items in one multi-select |
| `outbound_guard` | All sessions: deny text sent to GitHub or another outside service that carries atask item numbers, the thread name, report labels or the `[outbound]` words of the atask config, and atask item numbers that a commit or push adds to files |

## What this is not

- Not a session launcher: starting sessions is left to your own tools.
- Not subagents or Agent Teams: each role is an independent Claude Code session.
- Not a replacement store: atask is the only record; the plugin keeps no state of its own.

## Development

From the repository root:

```bash
make plugin-test                              # unit tests with an atask stub
make build && make plugin-test-integration ATASK=bin/atask   # tests against the atask built here
make plugin-lint                              # shellcheck and the forbidden-word check
make plugin-validate                          # claude plugin validate (not --strict: it warns that plugin.json has no version, on purpose)
```

The plugin has no version number: `plugin.json` has no `version`, and the commit of `main` is its version (`atask-agent version` prints it). Changes are in [CHANGELOG.md](CHANGELOG.md). The repository's tags (`vX.Y.Z`) are atask's, not the plugin's.

## License

[MIT](../../LICENSE)

---

## 日本語

Claude Code のプラグインです。このリポジトリの [atask](../../README.md) の CLI を使って、エージェントのセッションをまたいだタスク管理をできるようにします。

まとめ役（coordinator）1 つと、作業者（worker）・設計者（designer）をいくつか、別々の Claude Code セッションで動かします。各セッションは起動時に自分の役割の指示を受け取り、atask に報告（start・decision・question・request・blocker・done）を書き、まとめ役が返事をします。記録はすべて atask に残るので、セッションをどう起動したかに依りません。

プラグインがすること: 起動のたびに役割の指示と thread を入れる。`/atask:setup` が config と役割ファイルを書く。報告・返事待ち・まとめ役の inbox・セッション間の引き継ぎのスキル。作業者・設計者の Stop hook。しないこと: セッションの起動（[これは何ではないか](#これは何ではないか)）。

> プラグインに版の番号はなく、このリポジトリのコミットが版です。変更は [CHANGELOG.md](CHANGELOG.md) にあります。

### 必要なもの

- `PATH` に atask（プラグインと同じコミットのもの。プラグインを main から入れたなら `go install github.com/kmk2t/atask/cmd/atask@main`）と、その workspace（プロジェクトで `atask init`）
- `bash` と `git`
- macOS か Linux（Windows は対象外）

### 入れ方

```bash
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

`claude plugin install` の最後に「3 userConfig options not yet set」のような行が出ますが問題ありません。3 つの設定（[設定](#設定)）は、変えるまで有効として動きます。設定するときは、セッションで `/plugin configure atask@atask` を実行するか、`claude plugin install` に `--config KEY=VALUE` を付けます。

入れずに手元の clone で試すときは、リポジトリのルートで `claude --plugin-dir plugins/atask`。

#### 更新

リポジトリは public なので、marketplace を足すのに git の認証やトークンは要りません。公式以外の marketplace の自動更新は既定で切れています（`/plugin` の Marketplaces タブで有効にします）。手で更新するときは `claude plugin marketplace update atask`。atask 本体も同時に上げます（`go install github.com/kmk2t/atask/cmd/atask@latest`）。

外からの pull request は受け付けません（[CONTRIBUTING.md](../../CONTRIBUTING.md#日本語)）。

### プロジェクトの準備

プロジェクトで `claude` を起動し、`/atask:setup` を 1 回実行します（workspace が無ければ `atask init` も実行します）。構成（solo: まとめ役と作業者 / team: 設計者も）、守るラベル、担当者名、既定の役割を聞き、`.atask/config.toml` と `.atask/roles/*.md` を書きます。すでにあって内容が違うファイルは差分を見せ、答えを受けるまで上書きしません。`.claude/settings.json` に `Bash(atask *)`・`Bash(atask-agent *)` を足すかも聞きます（atask の呼び出しごとに確認が出なくなります）。役割ファイルは自由に直してかまいません。指示はセッションの起動時に読むので、直したら動いているセッションを再起動してください。

### 役割ごとの使い方

| 役割 | 起動時に入るもの | やること |
|------|------------------|----------|
| coordinator（まとめ役） | 役割の指示。プロンプトのたびに自分あての件数 | `/atask:inbox` で待っているものを順に処理（request の承認・却下、返事、`done` の確認）。`/atask:ask-user` で人にしか決められないことを聞く。`atask-agent watch`（バックグラウンド）で新着を知る。`/atask:tickets` で作業項目を書く |
| worker（作業者） | 役割の指示と、開いている引き継ぎ | `/atask:report`（`atask post` の種類）。question・request のあとは `atask-agent wait <n>`。終わる前に `/atask:handoff` |
| designer（設計者） | 作業者と同じ | 作業者と同じ。設計したチケットは `/atask:tickets` で書く |

一回りの例: 作業者が `atask post start` を書き、あとで `atask post request 'PR 作成'` と `atask-agent wait <n>`。まとめ役は `/atask:inbox` で request を見て承認し（`atask done <n> -m '承認'`）、作業者の wait がそのメモつきで終わります。最後に作業者が `done` を書き、続きを別のセッションがやるなら `/atask:handoff` を実行し、同じ thread の次のセッションが起動時にそのメモを読みます。

### しくみ

セッションの起動時（resume・`/clear`・compact のときも）に `atask-agent context` を実行し、次をセッションの文脈に入れます。

- atask が使えるか（使えないときは直し方を 1 行だけ。セッションは普通に起動します）
- 役割と、その種類（`coordinator`・`worker`・`designer`）
- このセッションが書く thread
- 役割ごとの指示文

#### 役割

役割は atask の `[identity]` で決まります（`role_env` の環境変数。既定は `ATASK_ROLE`。無ければ `default_role`）。

指示文は atask の workspace の役割ファイル `.atask/roles/<役割>.md` から読みます。

```markdown
---
kind: worker            # coordinator / worker / designer
assignee: worker        # この役割が担当者として呼ばれる名前
coordinator: lead       # 報告を受けるまとめ役（worker・designer）
user: user              # 人間の担当者名
---
（この役割のセッションに入れる指示。10,000 文字より十分短く）
```

役割ファイルが無いとき、役割名が `coordinator`・`worker`・`designer` ならプラグインの既定（[templates/roles](templates/roles)）を使います。ほかの役割名には「役割ファイルが無い」とだけ伝え、種類を推測しません。

`/atask:setup` は同じ名前を config.toml の `[assignees]` にも書きます（人間の名前は person、まとめ役の名前・`worker`・`designer`（team のときだけ）は agent）。これで atask は `atask add -a`・`atask edit -a` でほかの担当者名を拒否し、`atask board` は人間の項目を先に出し、`atask web` は Board で開きます。名前が要るときはそこに足してください（`atask assignees` で一覧が出ます）。

#### thread

1 つの作業が 1 つの thread です。thread は atask が決めたもの（`[thread] env` の環境変数。既定は `ATASK_THREAD`。または `[[thread.rules]]`）を使います。どちらでも決まらないときは、git の作業ツリーのディレクトリ名（git の外なら今のディレクトリ名）を使い、セッションの Bash に export します。どのディレクトリでも `atask post start x` が書けます。

#### まとめ役の inbox

- `/atask:inbox`: まとめ役あての `waiting`・`review` を request → blocker → question → decision → done の順に出し、request は役割ファイルの基準で承認・却下し、答えられるものは答え、`done` は確かめてから閉じます。返事は `atask done <n> -m '…'` のメモに書き、聞いた側がそれを読みます。
- `/atask:ask-user`: 人にしか決められないものを集め、AskUserQuestion で 4 問ずつ聞き、答えを項目に書き戻します。
- `atask-agent watch [--timeout <秒>]`: （バックグラウンドで動かして）新しい waiting・review の項目が出るまで待ち、`new: atask-<番号> <thread> <種類> <題名>` を出して終わります（タイムアウトは終了コード 3）。`ATASK_AGENT_POLL` で確認の間隔（秒、既定 3）を変えられます。
- まとめ役のセッションでは、プロンプトのたびに自分あての件数を 1 行で知らせます。プラグインの設定 `inbox_hint` で切れます。ほかの役割には何も出しません。

#### 報告と返事待ち

- `/atask:report`: `atask post` の種類ごと（start・decision・question・request・blocker・done）の書き方。`/atask:tickets`: チケットのファイルを書いて `atask add` で登録します（設定に `[labels]` があるときは先に `atask labels add series …` で series を登録。先のチケットを待つものは `ready` ラベルではなく `-s blocked`）。
- `atask-agent wait <n> [--timeout <秒>]`: 項目 `<n>`（`atask-12` でも `12` でも）が `waiting`・`review` でなくなるまで待ち、状態と最後のコメントを出します。終了コード 0: 返事あり、5: タイムアウト。
- まとめ役の AskUserQuestion への PreToolUse hook: 番号で始まる問い・ラベル、番号と短い題名だけの説明、別の repo・タグが混ざる複数選択を止め、直し方（内容を平文で書く・番号は末尾の括弧・関連ごとに問いを分ける）を返します。言い回しでなく形（番号・長さ・タグ）で見るので、どの言語でも効きます。プラグインの設定 `ask_format_guard` で切れます。
- すべてのセッションの PreToolUse hook: GitHub など外のサービスに出る文（issue・PR・コメント・Release・コミットのメッセージ〈`gh`・`git commit`・`git push`〉、localhost 以外への `curl` など、タスク管理・チャットの CLI、`npm publish`、すべての `mcp__` のツール、`WebFetch`・`WebSearch`、公開する Artifact）から、ローカルの作業情報を止めます。止めるのは atask の項目番号（`atask-12`・`atask #12`）、宛先の repo の issue・PR に無い `#N`（4〜5 桁。`gh api` で確かめる。GitHub の外ではどの `#N` も）、`repo__task` のような組み合わせのこのセッションの thread 名、報告の書式（`[done]` など）、atask の設定の `[outbound]` の言葉と正規表現で、見つけた文字列と直し方を返します。コマンドの中のローカルのパス（`cd`・`--body-file`）とローカルの読み取り（`git log`・`atask`・ファイル）は見ません。`[outbound] exempt_repos` はこの運用そのものを扱う repo（項目番号だけ見る）、`[outbound] skip_tools` は見ないツールです。プラグインの設定 `outbound_guard` で切れます。
  - 拒否の理由には、当たった規則（`[item]`・`[ref]`・`[word]` など）と、当たった所の前後の文が出ます（`always_words_file` の語がある行の文は出しません）。`$XDG_STATE_HOME`（無ければ `~/.local/state`）の下に `claude-hooks` ディレクトリがあるか、`HOOK_DENY_LOG` でファイルを指すと、Claude Code の hook として止めたものを 1 行の JSON でも足します（`ts`・`hook` = `atask-outbound-guard`・`decision`・`rule`・`agent`・`role`・`session`・`cwd`・`tool`・`subject`・`reason`。ホームは `~`、よくある形の秘密は伏せ、1 MiB を超えたら `.1` に移します）。このディレクトリをプラグインが作ることはありません。
  - 同じ hook は、`git commit`・`git push` でファイル（文書・コードのコメント・設定など）に新しく入る atask の項目番号も、どの repo でも（exempt_repos でも）止めます。項目は手元にしかないので、repo から番号で指しても読む人には先が見えません。足す行と消す行を比べるので、repo に前からある行では止まらず、番号のある行を直す・動かすのは通ります。`git commit` は取り込まれる変更（index。`-a`・パスの指定・同じコマンドで先に `git add` があれば作業ツリーも）、`git push` はどのリモートにもまだ無いコミット（マージは除く）を見るので、直しのコミットを上に積めば通ります。例として番号の形を書くときは、数字の無い形（`atask-<n>`）にするか、その行に `outbound-guard: allow` と書くか、`.gitattributes` でファイルに git の属性 `outbound-guard=allow` を付けます（テストデータ・出力の例）。`owner/atask#N`（GitHub の参照）と `atask 0.x`・`atask-20260102.db` のような版・ファイル名は項目番号として扱いません。ほかの分類（thread 名・報告の書式・`[outbound]` の言葉）はファイルの中では見ません。
  - 個人名のように決して出してはいけない言葉は、atask の設定の `[outbound] always_words_file` が指す手元のファイルに書きます（1 行に 1 つ。一覧そのものは設定に入りません）。hook は見るものすべてで、どの repo でも（exempt_repos でも）止めます。ASCII の大文字小文字は区別せず、全角の英数字・記号は半角として読みます。止めたときの文には言葉ではなくファイルの行番号を出します。ファイルが無ければ何も変わりません。[設定](../../docs/ja/configuration.md#outbound) を参照。
- 作業者・設計者の Stop hook: `done`・`blocker`・`question`・`request`・`handoff` を 1 つも書かずに終わろうとしたら 1 回だけ止めます。プラグインの設定 `stop_guard` で切れます。

#### セッション間の引き継ぎ

- `/atask:handoff`: 同じ thread の次のセッションに渡すメモ（今の状態・次にやること・送れていない指示・人に聞くこと・関係する項目の番号）を、ラベル `handoff` の開いた項目として書きます。まとめ役は thread `coordinator` に書きます。
- セッション開始時に `atask-agent context` が、その thread の開いている `handoff`（まとめ役は thread `coordinator` も）を出し、読んだものは `atask done <n> -m 'handoff を受け取った'` で閉じるよう伝えます。
- config の `[post]` に `handoff` が無くても書けます（`atask add -l handoff --thread <thread>` に切り替えます）。
- Stop hook は `handoff` も報告として数えます。

#### セッションの起動

プラグインはセッションを起動しません。起動する側（人・端末の多重化ツール・スクリプト）が、役割と thread を環境変数で渡します。

```bash
ATASK_ROLE=worker ATASK_THREAD=web__login claude
```

`ATASK_ROLE`・`ATASK_THREAD` は既定の名前で、atask の config の `[identity] role_env`・`[thread] env` で変えられます。役割を渡さずに起動すると `default_role`（`/atask:setup` で決めます。既定は `coordinator`）になります。

### 設定

プラグインを有効にするとき（`/plugin`）に決めます。どれも既定は有効です。

| 設定 | 意味 |
|------|------|
| `inbox_hint` | まとめ役のセッション: プロンプトのたびに自分あての件数を 1 行で知らせる |
| `stop_guard` | 作業者・設計者のセッション: 報告せずに終わろうとしたら 1 回だけ止める |
| `ask_format_guard` | まとめ役のセッション: 番号だけで聞く・関係のない項目を 1 つの複数選択に混ぜる AskUserQuestion を止める |
| `outbound_guard` | すべてのセッション: GitHub など外のサービスに出る文に、atask の項目番号・thread 名・報告の書式・atask の設定の `[outbound]` の言葉があれば止める。コミット・push でファイルに新しく入る項目番号も止める |

### これは何ではないか

- セッションの起動の道具ではありません（起動は各自の道具に任せます）
- サブエージェントや Agent Teams ではありません（役割ごとに独立した Claude Code セッションです）
- atask の代わりの保存先ではありません（記録は atask だけ。プラグインは状態を持ちません）

### 開発

リポジトリのルートで:

```bash
make plugin-test                              # atask の stub を使った単体テスト
make build && make plugin-test-integration ATASK=bin/atask   # ここで build した atask でのテスト
make plugin-lint                              # shellcheck と禁止語のチェック
make plugin-validate                          # claude plugin validate (not --strict: it warns that plugin.json has no version, on purpose)
```

プラグインに版の番号はなく、このリポジトリの main のコミットが版です（`plugin.json` に `version` は書きません）。変更は [CHANGELOG.md](CHANGELOG.md) に書きます。リポジトリのタグ（`vX.Y.Z`）は atask（CLI）のもので、プラグインには付けません。

### ライセンス

[MIT](../../LICENSE)
