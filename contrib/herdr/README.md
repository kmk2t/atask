# herdr adapter example

An example of connecting atask to a session manager: a shell script that starts one agent session per task in a
herdr tab, waits for them, lists them and closes them. atask itself knows nothing about herdr; the
manager passes two environment variables when it starts a session and calls a few read-only commands.

- [config.example.toml](config.example.toml): a `.atask/config.toml` for this setup (thread names from the cwd as a
  fallback, who the `post` presets are assigned to, and what each role may do).
- [atask-herdr.sh](atask-herdr.sh): shell functions to `source` in the manager script. `open_count`, `keep_reason`,
  `pending_of` and `inbox_counts` have the same names, arguments and output as versions that grep one Markdown file
  per thread (`<thread>.md`), so a script that used those can switch without changing its callers. `atask_last_ask`
  prints the line to show for a thread that waits (`[name] yyyy-MM-dd HH:MM title (atask-number)`).
- [testdata/](testdata/): `expected.txt` is what the Markdown versions returned for five threads kept as Markdown
  files; `go test ./contrib/herdr` writes the same threads with `atask post` / `done` / `keep-open` (the scenes in
  `herdr_test.go`) and checks that `atask-herdr.sh` returns exactly that. `bench-counts.sh` times the queries.
  `config-0.x.toml` is a config written for atask 0.x; the test checks that it is still read.

## Starting a session

Give every session its thread and role:

```sh
# in the new tab, cwd = the task's worktree
ATASK_THREAD="${repo}__${task}" ATASK_ROLE=worker <agent command>
```

- `ATASK_THREAD` (`[thread] env`) is the thread every `atask post` of that session goes to. Without it,
  `[[thread.rules]]` derives the name from the cwd (see `config.example.toml`: `~/work/<repo>/<task>` →
  `<repo>__<task>`), so sessions started by hand land in the same thread.
- `ATASK_ROLE` (`[identity] role_env`) selects the `[policy.roles.*]` limits: in the example a worker may post,
  comment and keep-open, but not add, change or close items.
- `ATASK_DB` is not needed when the work root has `atask init` run on it (`.atask/` is found from the cwd upwards).
  Set it when the sessions work outside that tree.

## What to call

| Manager step | Question | Call | Function in atask-herdr.sh |
|--------------|----------|------|----------------------------|
| wait | did a session write something that needs an answer? | `atask counts --format tsv` every few seconds; a thread whose count grew has a new item posted as `waiting` or `review` | `inbox_counts` |
| wait | what to show for it? | the number from `atask awaiting`, then `atask show --format tsv <number>` (one line: `id status priority title assignee labels thread created_at updated_at closed_at body`) | `atask_last_ask` |
| list | is the session waiting for a reply? | `atask awaiting --format tsv <thread>` (prints `name<TAB>number`, or nothing) | `pending_of` |
| list / close | is anything still waiting for an answer or a check? | `atask open-count --format tsv <thread>` (`-` if the thread has no items) | `open_count` |
| list / close | should the session be kept open? | `atask keep --format tsv <thread>` (the reason, or nothing) | `keep_reason` |

The manager answers with `atask done <number> -m "<answer>"`; `awaiting` then prints nothing. A manager typically
closes a session only when `open-count` is `0` (or `-`) and `keep` prints nothing; a worker records
`atask keep-open "<reason>"` (and later `atask keep-open --off`) when, say, a dev server must keep running.

The functions take inbox file names (`<thread>.md`) like the Markdown versions did; the thread is the name without
`.md`, and `inbox_counts` prints `<thread>.md<TAB><n>`. Thread names are assumed to be plain file names (no `/`).
`ATASK_BIN` chooses the atask command (default `atask`).

Speed: `go test ./internal/cli -run TestCountsSpeed -v` times `atask counts` over 100 threads and 5,000 items
(it must stay under 50 ms); `testdata/bench-counts.sh bin/atask` times all four with the process start included.

## 日本語

atask をセッション管理（タスクごとに herdr の tab でエージェントを起動し、待ち、一覧にし、閉じる shell スクリプト）に
つなぐ例です。atask 本体は herdr を知りません。セッション管理は、起動時に環境変数を2つ渡し、読み取りだけのコマンドを呼びます。

- [config.example.toml](config.example.toml): この形で使う `.atask/config.toml`（cwd から thread 名を作る予備の規則、`post` の
  プリセットの担当者、役割ごとにできること）。
- [atask-herdr.sh](atask-herdr.sh): セッション管理のスクリプトで `source` する関数。`open_count`・`keep_reason`・`pending_of`・
  `inbox_counts` は、thread ごとの md（`<thread>.md`）を grep する版と同じ名前・引数・出力なので、呼び出し側を変えずに切り替えられます。
  `atask_last_ask` は、返事待ちの thread について表示する 1 行（`[名前] yyyy-MM-dd HH:MM 件名 (atask-番号)`）を出します。
- [testdata/](testdata/): `expected.txt` は、md で持っていた 5 つの thread に md 版の関数が返した値です。`go test ./contrib/herdr` が
  同じ thread を `atask post` / `done` / `keep-open` で書き（`herdr_test.go` の場面）、`atask-herdr.sh` の結果がそれと同じことを確かめます。
  `bench-counts.sh` は問い合わせの時間を測ります。`config-0.x.toml` は atask 0.x 向けに書いた設定で、今も読めることをテストします。

### セッションの起動

セッションごとに thread と役割を渡します。

```sh
# 新しい tab で。cwd はタスクの worktree
ATASK_THREAD="${repo}__${task}" ATASK_ROLE=worker <エージェントのコマンド>
```

- `ATASK_THREAD`（`[thread] env`）: そのセッションの `atask post` が入る thread。なければ `[[thread.rules]]` が cwd から名前を作るので
  （`config.example.toml` では `~/work/<repo>/<task>` → `<repo>__<task>`）、手で起動したセッションも同じ thread に入ります。
- `ATASK_ROLE`（`[identity] role_env`）: `[policy.roles.*]` の制限を選びます。例では worker は post・comment・keep-open ができ、
  項目を足す・直す・閉じることはできません。
- `ATASK_DB`: 作業ルートで `atask init` してあれば要りません（cwd から上へ `.atask/` を探します）。その外で作業するときに渡します。

### 何を呼ぶか

| セッション管理の場面 | 知りたいこと | 呼ぶもの | atask-herdr.sh の関数 |
|----------------------|--------------|----------|------------------------|
| wait | 返事の要るものが書かれたか | 数秒ごとに `atask counts --format tsv`。数が増えた thread に、`waiting` / `review` として post された項目が増えた | `inbox_counts` |
| wait | 何と表示するか | `atask awaiting` の番号で `atask show --format tsv <番号>`（1 行。列は `id status priority title assignee labels thread created_at updated_at closed_at body`） | `atask_last_ask` |
| list | 返事待ちか | `atask awaiting --format tsv <thread>`（`名前<TAB>番号`。なければ何も出さない） | `pending_of` |
| list / close | 返事待ち・確認待ちが残っているか | `atask open-count --format tsv <thread>`（thread の項目がなければ `-`） | `open_count` |
| list / close | 開けたままにするか | `atask keep --format tsv <thread>`（理由。なければ何も出さない） | `keep_reason` |

管理する側は `atask done <番号> -m "<返事>"` で返事をします（`awaiting` は空になります）。閉じるのはふつう `open-count` が `0`（か `-`）で
`keep` が空のときだけです。dev サーバーを動かしたままにするときなどは、作業側が `atask keep-open "<理由>"`（止めたら `atask keep-open --off`）を書きます。

関数の引数は md 版と同じ inbox のファイル名（`<thread>.md`）で、`.md` を除いたものを thread 名にします。`inbox_counts` は
`<thread>.md<TAB><数>` を出します。thread 名はそのままファイル名に使える（`/` を含まない）前提です。atask のコマンドは `ATASK_BIN`
（既定 `atask`）で変えられます。

速さ: `go test ./internal/cli -run TestCountsSpeed -v` が、thread 100 件・項目 5,000 件での `atask counts` の時間を測ります（50 ms 未満であること）。
プロセスの起動込みの時間は `testdata/bench-counts.sh bin/atask` で 4 つとも測れます。
