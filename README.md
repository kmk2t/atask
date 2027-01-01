# atask

A small task list for AI agents and humans who work at the same time, backed by SQLite.

[日本語](#日本語)

## What it is for

1. **Todos** — what needs doing, who has it, how urgent it is, and whether it is done.
2. **Talk between sessions** — an agent working on something reports to whoever coordinates the work
   (started, decided, a question, a request for approval, blocked, done), and gets an answer.

Both are the same thing: an **item** that someone has to deal with. What differs is only whose turn it
is, so an item has a **status** (to do, waiting for an answer, waiting for a check, done) and an
**assignee** (who moves next). Every item is changed one at a time by its number, so several agents can
write at once without clobbering each other.

## Install

```sh
go install github.com/kmk2t/atask/cmd/atask@latest
# or, from a checkout
make install
```

No cgo is needed (the SQLite driver is pure Go).

The module path is `github.com/kmk2t/atask`. The repository is public, so `go install` needs no
`GOPRIVATE`, token or `gh` setup. A `GOPRIVATE` that covers `github.com/kmk2t` also
works (Go then fetches from GitHub directly instead of the public proxy); `go env -u GOPRIVATE` removes it.

`@latest` is the newest release tag (`vX.Y.Z`); `@main` is the head of `main`, and `make install` builds the checkout.
`atask version` prints the tag (`atask v0.0.1`), or the commit when built with `make`.

## The six commands you will use

```sh
atask init                                  # once: creates ./.atask/ (the database and config.toml)

atask add "Write the release notes" -l docs -a alice -p 1   # => 12
atask ls                                    # what is not finished, most urgent first
# atask-12   P1 Write the release notes +docs @alice
# atask-9       Update the CI image @bob
atask show 12                               # the description and the comments
atask edit 12 -s waiting -a bob             # it now waits for bob's answer
atask comment 12 "Draft is in docs/notes.md"
atask done 12 -m "published"                # or: atask cancel 12 -m "not needed"
```

| Command | What it does |
|---------|--------------|
| `atask add <title>` | add an item and print its number |
| `atask ls` | list unfinished items, most urgent first; filter with `-s`, `-a`, `-l`, `--thread`, `--mine`, `--since`, `--grep`, `--due-by` |
| `atask show <n>` | one item in full, with its comments |
| `atask edit <n>` | change its title, description, status, assignee, priority, labels, thread, due date (`--due`) or links (`--link`, `--unlink`) |
| `atask done <n>... [-m <note>]` | finish it (several numbers: one note for all). `atask cancel <n>... -m <reason>` closes as not done; `atask reopen <n>` opens it again |
| `atask comment <n> <text>` | add a comment: an answer, a progress note |

An item can have one due date (`--due 2027-01-08`, the day to have it done by or to look at it again) and any
number of links (`--link 'https://github.com/example/web/pull/19 PR 19'`), on `add` and on `edit`.
`atask ls --due-by today` lists what is due or overdue ([details](docs/en/items.md#due-date)).

`atask report <n> <text>` records what was done on an item (pull requests and releases as URLs, findings) in
words that can go outside as they are: before it is written it is checked for item numbers, `#12`, thread names,
local paths and the like, and refused if it has any. `atask report <n>` prints it, ready to be the background of
a GitHub pull request or issue ([details](docs/en/items.md#report)).

Text for people writes an item number as `atask-12` (`ls`, `show`, errors, `atask web`), so it is not taken for a
GitHub pull request or issue (`#12`). `<n>` may be `atask-12` or `12`; what scripts read (the number `add` prints,
`tsv`, `json`) stays the bare number.

To see the same in a browser, run `atask web`: **Now** (whose turn it is, and the threads at work), **Map** (all the work on one screen, then a board with a column per state), **Timeline**
(one thread from start to end with the waits in it, or what happened each day), **Items**
(the list with filters, grouped by status, assignee or a label group), **Labels** (a table of the unfinished items by label and status), one item with its report and comments,
and answer, done, comment, adding to the report, status, priority and labels, on 127.0.0.1 only. `atask web --lan` also prints a URL (with a password of this run
in it) and a QR code for a phone on the same Wi-Fi ([details](docs/en/commands.md#web)).

Every flag of every command is in
[docs/en/commands.md](docs/en/commands.md).

### Status and assignee

| Status | Meaning | Who moves |
|--------|---------|-----------|
| `open` | to do | the assignee works on it |
| `waiting` | it cannot go on without an answer | the assignee answers |
| `review` | reported as finished | the assignee checks it |
| `done`, `cancelled` | finished, or dropped (with a reason) | nobody |

`atask ls -a alice` is everything that is alice's turn. `atask ls -s waiting,review` is everything that is
stuck on someone. `atask board` puts every unfinished item under whose turn it is: waiting for people, waiting
for an answer or a check, in progress ([commands](docs/en/commands.md#board)).

Assignees are free until `[assignees]` in config.toml lists the names that may be used, each a person or an
agent with what it is for; then `add -a` and `edit -a` refuse the others with a hint. `atask assignees` lists
them with their numbers of items and renames one on every item (`rename`)
([configuration](docs/en/configuration.md#assignees)).

`[status]` in config.toml can add statuses that put an item aside, such as `backlog` (`kind = "parked"`): not
finished, not waiting for an answer, and not in the default `atask ls` (`atask ls -s backlog` shows them).
`atask statuses` lists every status with its description and number of items ([items](docs/en/items.md#parked-statuses)).

Labels are free until `[labels]` in config.toml lists the ones that may be used, each with what it is for and who
puts it on; then `add -l` and `edit -l` refuse the others with a hint (a near name, how to add one). `atask labels`
lists them with their numbers of items, and tidies them (`merge`, `--prune`)
([items](docs/en/items.md#allowed-labels-and-what-they-are-for)).

## Talking between sessions

A working session writes to the coordinator with `post`. It is a short form of `add` that files the item
under the session's own **thread** (the name of that piece of work) with a status and an assignee taken
from a preset, and labels it with the preset's name:

```sh
export ATASK_THREAD=web__login              # usually set by whatever starts the session

atask post start "Login form"               # a record; filed as done
atask post question "Password reset in the first version?" --body-file - <<'EOF'
1. Include password reset? → suggested: no (there is no mail service yet)
EOF
# => 31                                     # waiting for the coordinator's answer
atask post request "Create the PR" -b "branch: feature/login, checked: make test"
atask post done "Login form" -b "PR #5, merged as abc1234"   # review: the coordinator checks it
```

The coordinator reads what is stuck on them and answers:

```sh
atask ls -s waiting,review
# atask-33      [review] Login form +done (web__login)
# atask-32      [waiting] Create the PR +request (web__login)
# atask-31      [waiting] Password reset in the first version? +question (web__login)
atask done 31 -m "No. Leave it out."        # the note is kept as a comment
atask edit 31 -a carol                      # or: hand the question to someone else
atask ls --thread web__login --all          # the whole conversation, in order
# atask-30      [done] Login form +start
# atask-31      [done] Password reset in the first version? +question @carol
# atask-32      [waiting] Create the PR +request
# atask-33      [review] Login form +done
```

| `atask post <name>` | Status | For |
|---------------------|--------|-----|
| `start`, `decision` | `done` | reports that need no answer; they are only a record |
| `question`, `request`, `blocker` | `waiting` | things the session cannot go on without |
| `done` | `review` | "I am finished, please check" |

The presets are configured (`[post]`), including who they are assigned to: with `assignee = "lead"` the
lines above also show `@lead`, and `atask ls -a lead` is the coordinator's list. Without it the assignee is empty.

A session that must stay up (a dev server is running) says so with `atask keep-open "dev server"`, and
takes it back with `atask keep-open --off`.

Each session can be given a **role**, and the config can say what a role may not do — for example, that
workers may only comment on items labelled `feature` and ask for a check, while the coordinator closes them.
A refused command exits with code `4`.

## Documentation

| Page | What is in it |
|------|---------------|
| [Commands](docs/en/commands.md) | Every command and every flag, with examples and their output; moving an older database (`atask migrate`) |
| [Items](docs/en/items.md) | The fields, the statuses and how they change, assignee, priority, labels, threads, comments |
| [Configuration](docs/en/configuration.md) | Where the data lives, every key of `config.toml` and its default, backups, mistakes that are and are not caught |
| [Roles and limits](docs/en/roles.md) | `role_env` and `default_role`, the deny list, guard labels (`guard_labels` / `guarded`), a table of what is refused when, what a refusal prints |
| [Working in several sessions](docs/en/workflow.md) | A config for a lead, workers and designers, and a piece of work from the first report to the lead closing it |
| [Scripting](docs/en/scripting.md) | `--format tsv` / `json` for each command, exit codes, the four read-only commands for session managers |

Also: [contrib/herdr/](contrib/herdr/) (an example session manager built on atask).

Good to know before you start:

- Nothing is ever deleted (cancel an item instead), and no command changes many items at once.
- The workspace is found like `.git`: `--db <path>` → `ATASK_DB` → `.atask/` in the current directory or a
  parent → `~/.local/share/atask/`. `atask config show` tells which one is in use. When `ATASK_DB` points to
  another database than the `.atask/` of the current directory, atask refuses to write; tests and samples use a
  temporary workspace ([configuration](docs/en/configuration.md#tests-samples-and-screenshots)).
- Scripts should use `--format tsv` or `json`. Exit codes: `0` ok, `1` usage or config error, `2` not found,
  `3` wrong state, `4` refused by policy.
- The limits per role guard against mistakes; they are not security.

## Claude Code plugin

[plugins/atask](plugins/atask/README.md) is a Claude Code plugin that gives each agent session the instructions for its
role (coordinator, worker or designer) and its thread when it starts, so the sessions report to each other through atask.
It does not start sessions, and needs atask from the same commit as the plugin (`go install …@main` when the
plugin comes from `main`). Setup, usage by role and the options are in its README.

```sh
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

## Development

```sh
make test vet   # everything (what release-check.yml runs; CI on a pull request runs only what changed)
make build      # bin/atask
make plugin-test plugin-lint   # the Claude Code plugin (plugins/atask/README.md)
```

## Contributing

This repository does not accept pull requests from outside contributors: only collaborators can open them.
Bug reports are welcome as issues; see [CONTRIBUTING.md](CONTRIBUTING.md), and [SECURITY.md](SECURITY.md) for
security problems.

## License

[MIT](LICENSE)

---

## 日本語

複数の AI エージェントと人間が同時に使う、SQLite の小さなタスク管理です。

### 何に使うか

1. **todo** — やること。誰が持っているか、どれくらい急ぐか、終わったか。
2. **セッション間のやりとり** — 作業するエージェントが、まとめ役に報告し（着手・仮決め・質問・承認の依頼・困りごと・完了）、返事をもらう。

どちらも同じ「**項目**」（誰かが処理して終わらせるもの）です。違うのは「今だれの番か」だけなので、項目は
**ステータス**（やる・返事待ち・確認待ち・終わった）と**担当者**（次に動く人）を持ちます。
番号を指して 1 件ずつ変えるので、何人が同時に書いても他の人の書き込みを壊しません。

### インストール

```sh
go install github.com/kmk2t/atask/cmd/atask@latest
# リポジトリを clone したなら
make install
```

cgo は要りません。

モジュールのパスは `github.com/kmk2t/atask` です。リポジトリは public なので、`go install` に `GOPRIVATE`・トークン・
`gh` の設定は要りません。`GOPRIVATE` に `github.com/kmk2t` が入っていても動きます
（公開プロキシを通さず GitHub から直接取ります）。外すときは `go env -u GOPRIVATE` です。

`@latest` は最新のリリースタグ（`vX.Y.Z`）、`@main` は main の先頭、`make install` は手元の checkout を build します。
`atask version` はタグ（`atask v0.0.1`）を、`make` で build したときはコミットを出します。

### よく使う 6 つのコマンド

```sh
atask init                                  # 最初に 1 回。./.atask/（DB と config.toml）を作る

atask add "リリースノートを書く" -l docs -a alice -p 1   # => 12
atask ls                                    # 終わっていない項目。急ぐものから
# atask-12   P1 リリースノートを書く +docs @alice
# atask-9       CI のイメージを更新 @bob
atask show 12                               # 説明とコメント
atask edit 12 -s waiting -a bob             # bob の返事待ちにする
atask comment 12 "下書きは docs/notes.md"
atask done 12 -m "公開した"                 # やめるときは atask cancel 12 -m "不要になった"
```

| コマンド | すること |
|----------|----------|
| `atask add <題名>` | 項目を足して番号を出す |
| `atask ls` | 終わっていない項目を、急ぐものから。絞り込みは `-s`・`-a`・`-l`・`--thread`・`--mine`・`--since`・`--grep`・`--due-by` |
| `atask show <番号>` | 1 件の全部（説明とコメント） |
| `atask edit <番号>` | 題名・説明・ステータス・担当者・優先度・ラベル・thread・期日（`--due`）・リンク（`--link`・`--unlink`）を直す |
| `atask done <番号>... [-m <メモ>]` | 終わらせる（番号を複数渡すと同じメモで閉じる）。やめたものは `atask cancel <番号>... -m <理由>`、戻すのは `atask reopen <番号>` |
| `atask comment <番号> <本文>` | コメントを足す（返事・経過のメモ） |

項目には、期日を 1 つ（`--due 2027-01-08`。その日までに終わらせる日、または見直す日）と、リンクを何本でも
（`--link 'https://github.com/example/web/pull/19 PR 19'`）付けられます。`add` でも `edit` でも付けられます。
`atask ls --due-by today` は、期日が来たもの・過ぎたものを出します（[詳しく](docs/ja/items.md#期日)）。

`atask report <番号> <本文>` は、その項目で何をしたか（PR・Release の URL・調べたこと）を、そのまま外に出せる形で残します。
書く前に、項目番号・`#12` の形・thread 名・ローカルのパスなどが無いかを調べ、あれば書きません。`atask report <番号>` で出して、
GitHub の PR・issue の背景にそのまま使えます（[詳しく](docs/ja/items.md#report)）。

人が読む出力（`ls`・`show`・エラー・`atask web`）は項目の番号を `atask-12` と書きます。GitHub の PR・issue の番号（`#12`）と
取り違えないためです。`<番号>` は `atask-12` でも `12` でも。スクリプトが読む出力（`add` が出す番号・`tsv`・`json`）は数字のままです。

同じものをブラウザで見るのは `atask web` です（**Now**〈誰の番か・動いている thread〉、**Map**〈仕事の全体の地図と、状態ごとの列の板〉、**Timeline**〈1 つの thread の始めから終わりまでと、その間の待ち。日ごとの出来事〉、**Items**〈絞り込みと、ステータス・担当者・ラベルの組での束ね〉、**Labels**〈終わっていない項目をラベルとステータスで数えた表〉、
1 件と report・コメント、返事・done・コメント・report に足す・ステータス・優先度・ラベル。
127.0.0.1 だけ）。`atask web --lan` は、同じ Wi-Fi のスマホで開く URL（この起動の合言葉入り）と QR コードも出します
（[詳しく](docs/ja/commands.md#web)）。

全コマンドの全フラグは [docs/ja/commands.md](docs/ja/commands.md) にあります。

#### ステータスと担当者

| ステータス | 意味 | 動く人 |
|------------|------|--------|
| `open` | やること | 担当者が進める |
| `waiting` | 返事がないと進めない | 担当者が返事をする |
| `review` | 終わったと報告した | 担当者が確かめる |
| `done`・`cancelled` | 終わった・やめた（理由つき） | なし |

`atask ls -a alice` は alice の番のもの全部、`atask ls -s waiting,review` は誰かの番で止まっているもの全部です。`atask board` は、終わっていない項目すべてを誰の番かで分けて出します
（人の返事待ち・返事や確かめの待ち・進行中。[詳しく](docs/ja/commands.md#board)）。

担当者は、config.toml の `[assignees]` に使ってよい名前を書くまでは自由です。書くと、それぞれ人かエージェントかと何のための名前かを持ち、
`add -a` と `edit -a` はほかの名前を hint つきで拒否します。`atask assignees` は名前を項目の数つきで出し、`rename` は名前を
すべての項目で付け直します（[設定](docs/ja/configuration.md#assignees)）。

config.toml の `[status]` で、`backlog` のような「置いておく」ステータス（`kind = "parked"`）を足せます。終わっていない・返事待ちに数えない・
ふだんの `atask ls` に出ない（`atask ls -s backlog` で出る）ステータスです。`atask statuses` が、ステータスごとに説明と項目の数を出します
（[項目](docs/ja/items.md#置いておくステータスparked)）。

ラベルは自由に付けられますが、config.toml の `[labels]` に使ってよいラベルを説明（何のための印か・誰が付けるか）つきで書くと、
`add -l`・`edit -l` はほかのラベルを hint（近い名前・足し方）つきで拒否します。`atask labels` がラベルごとに説明と項目の数を出し、
整理（`merge`・`--prune`）もします（[項目](docs/ja/items.md#付けてよいラベルと説明)）。

### セッション間のやりとり

作業するセッションは `post` で書きます。`add` の短い書き方で、そのセッションの **thread**（作業の名前）に、
プリセットで決めたステータスと担当者の項目を作り、プリセットの名前をラベルに付けます。

```sh
export ATASK_THREAD=web__login              # ふつうはセッションを起動する側が渡す

atask post start "ログインフォーム"         # 記録。はじめから done
atask post question "初版にパスワードリセットを含めるか" --body-file - <<'EOF'
1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）
EOF
# => 31                                     # waiting（まとめ役の返事待ち）
atask post request "PR 作成" -b "ブランチ: feature/login、確認: make test"
atask post done "ログインフォーム" -b "PR #5、マージのコミット abc1234"   # review（まとめ役が確かめる）
```

まとめ役は、自分の番で止まっているものを読んで返事をします。

```sh
atask ls -s waiting,review
# atask-33      [review] ログインフォーム +done (web__login)
# atask-32      [waiting] PR 作成 +request (web__login)
# atask-31      [waiting] 初版にパスワードリセットを含めるか +question (web__login)
atask done 31 -m "含めない"                 # メモはコメントとして残る
atask edit 31 -a carol                      # または、質問を別の人に回す
atask ls --thread web__login --all          # その作業のやりとりを順番に
# atask-30      [done] ログインフォーム +start
# atask-31      [done] 初版にパスワードリセットを含めるか +question @carol
# atask-32      [waiting] PR 作成 +request
# atask-33      [review] ログインフォーム +done
```

| `atask post <名前>` | ステータス | 使いどころ |
|---------------------|------------|------------|
| `start`・`decision` | `done` | 返事の要らない報告（記録として残るだけ） |
| `question`・`request`・`blocker` | `waiting` | 返事がないと進めないこと |
| `done` | `review` | 「終わったので確かめてほしい」 |

プリセット（名前・ステータス・誰に割り当てるか）は設定の `[post]` で決めます。`assignee = "lead"` と書けば、上の行に `@lead` も出て、
`atask ls -a lead` がまとめ役の一覧になります。書かなければ担当者は空です。

動かしたままにするもの（dev サーバーなど）があるセッションは `atask keep-open "dev サーバー"` と書き、止めたら `atask keep-open --off` にします。

セッションごとに**役割**を持たせ、役割ごとに「してはいけないこと」を設定に書けます。たとえば、ラベル `feature` の付いた項目には、
作業者はコメントと「確かめてほしい」だけができ、閉じるのはまとめ役、という形です。拒否されたコマンドは終了コード `4` で止まります。

### ドキュメント

| ページ | 書いてあること |
|--------|----------------|
| [コマンド](docs/ja/commands.md) | 全コマンドと全フラグ（例と出力つき）、古い形の DB の移し方（`atask migrate`） |
| [項目](docs/ja/items.md) | フィールド、ステータスとその変え方、担当者、優先度、ラベル、thread、コメント |
| [設定](docs/ja/configuration.md) | 置き場、`config.toml` の全部のキーと既定、バックアップ、見つけてくれる間違いと見つけてくれない間違い |
| [役割と制限](docs/ja/roles.md) | `role_env` と `default_role`、deny の一覧、守るラベル（`guard_labels` / `guarded`）、どの操作がいつ拒否されるかの表、拒否のときの出力 |
| [複数のセッションで使う](docs/ja/workflow.md) | まとめ役・作業者・設計者の設定例と、最初の報告からまとめ役が閉じるまでの流れ |
| [スクリプトから使う](docs/ja/scripting.md) | コマンドごとの `--format tsv` / `json`、終了コード、セッションを管理する側のための読み取り専用の 4 つのコマンド |

ほかに、[contrib/herdr/](contrib/herdr/)（atask の上に作ったセッション管理の例）があります。

先に知っておくこと:

- 項目は消しません（やめたものは cancel）。まとめて変えるコマンドもありません。
- workspace は `.git` と同じように探します: `--db <path>` → `ATASK_DB` → cwd から上へ `.atask/` → `~/.local/share/atask/`。
  どれを使っているかは `atask config show` で分かります。`ATASK_DB` が今のディレクトリの `.atask/` と別の DB を指していると、
  atask は書きません。テストと見本は一時の workspace を使います（[設定](docs/ja/configuration.md#テスト見本スクショ)）。
- スクリプトからは `--format tsv` か `json` を使ってください。終了コード: `0` 成功 / `1` 使い方・設定の誤り / `2` 見つからない /
  `3` 状態が合わない / `4` policy で拒否。
- 役割ごとの制限は、うっかりを防ぐためのものです。セキュリティの仕組みではありません。

### Claude Code のプラグイン

[plugins/atask](plugins/atask/README.md#日本語) は Claude Code のプラグインです。エージェントの各セッションに、起動時に役割
（まとめ役・作業者・設計者）の指示と thread を渡し、セッション同士が atask で報告し合えるようにします。
セッションの起動はしません。プラグインと同じコミットの atask が要ります（プラグインを main から入れたなら `go install …@main`）。準備・役割ごとの使い方・設定は、そちらの README にあります。

```sh
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

### 開発

```sh
make test vet   # 全部（release-check.yml と同じ。PR の CI は変更に関係するものだけ）
make build      # bin/atask
make plugin-test plugin-lint   # Claude Code のプラグイン（plugins/atask/README.md）
```

### 貢献について

このリポジトリは外からの pull request を受け付けません（作れるのは collaborator だけです）。不具合の知らせは issue で
受けます。詳しくは [CONTRIBUTING.md](CONTRIBUTING.md#日本語)、セキュリティの問題は [SECURITY.md](SECURITY.md#日本語) を
見てください。

### ライセンス

[MIT](LICENSE)
