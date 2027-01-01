# 設定

[English](../en/configuration.md) · ほかのページ: [コマンド](commands.md) · [項目](items.md) ·
[役割と制限](roles.md) · [複数のセッションで使う](workflow.md) · [スクリプトから使う](scripting.md)

- [置き場](#置き場) · [環境変数](#環境変数) · [バックアップ](#バックアップ)
- [config.toml](#configtoml): [`[identity]`](#identity) · [`[thread]`](#thread) · [`[post]`](#post) ·
  [`[policy]`](#policy) · [`[outbound]`](#outbound)
- [書き間違い](#書き間違い) · [古い atask 向けに書いた設定](#古い-atask-向けに書いた設定)

## 置き場

**workspace** は、DB と設定ファイルを置くディレクトリです。

```
.atask/
  atask.db        DB（SQLite。使っているあいだ、隣に atask.db-wal と atask.db-shm ができる）
  config.toml     設定（なくてもよい）
  backups/        DB のコピー
```

atask は次の順で workspace を探し、最初に当てはまったものを使います。

| # | もと | `found by` | |
|---|------|-----------|---|
| 1 | `--db <path>` | `flag` | workspace のディレクトリか、DB のファイル（そのときの設定は、そのファイルの隣の `config.toml`）。相対パスは今のディレクトリから |
| 2 | `ATASK_DB` | `env` | `--db` と同じ |
| 3 | 今のディレクトリか、いちばん近い親にある `.atask/` | `search` | `.git` と同じ探し方 |
| 4 | `$XDG_DATA_HOME/atask/`（既定は `~/.local/share/atask/`） | `xdg` | ほかに見つからないとき |

どれを使っているかは `atask config show` で分かります。

```console
$ atask --db ~/cfg/star config show | head -3
workspace: ~/cfg/star (found by flag)
database:  ~/cfg/star/atask.db
config:    ~/cfg/star/config.toml
$ ATASK_DB=~/cfg/star/atask.db atask config show | head -3
workspace: ~/cfg/star (found by env)
database:  ~/cfg/star/atask.db
config:    ~/cfg/star/config.toml
$ cd / && atask config show | head -3
workspace: ~/.local/share/atask (found by xdg)
database:  ~/.local/share/atask/atask.db
config:    ~/.local/share/atask/config.toml (not found; using defaults)
```

`atask init [dir]` は、ディレクトリ（既定は今のディレクトリ）に `.atask/` を作ります。そのディレクトリと、その下で実行したコマンドは、
この workspace を見つけます。`init` をしていなければ、DB を使う最初のコマンドが、上の表の指す先（`~/.local/share/atask/` か `--db` のパス）に DB を作ります。

DB はローカルのディスクに置いてください（ネットワークドライブや同期フォルダでは SQLite の WAL が壊れることがあります）。
複数のプロセスが同時に読み書きできます。書き込みは、ほかの書き込みが終わるのを 5 秒まで待ちます。DB をほかの道具で直接書き換えないでください。

### ATASK_DB と今のディレクトリが食い違うとき

`ATASK_DB` がある DB を指していて、今のディレクトリに別の workspace（今のディレクトリの `.atask/` か、`ATASK_DB` の workspace
を置いたディレクトリの中にある `.atask/`）があるとき、atask は書きません。変更するコマンドと `atask web`・`atask migrate --apply` は、
理由を出して終了コード 4 で終わります。読み取りは、標準エラーに警告を出して続けます。テストや見本のスクリプトが、セッションの
`ATASK_DB` が本物の DB を指したまま、新しいディレクトリで `atask init .` をしたときがこれに当たります。`--db` は確かめません。

```console
$ echo "$ATASK_DB"
~/work/.atask
$ cd ~/work/repo/sample && atask init . && atask add 'sample item'
atask: refused to write: ATASK_DB points to ~/work/.atask/atask.db, but the current directory has its own workspace ~/work/repo/sample/.atask
  hint: a test or a sample: unset ATASK_DB (or pass --db ~/work/repo/sample/.atask); to write to ATASK_DB's database from here, pass --db "$ATASK_DB"
```

もっと上で見つかった、`ATASK_DB` の木の外の workspace は対象にしません（`ATASK_DB` を一時の DB にしたテストが、本物の
workspace の下で動くのはそのまま通ります）。自分の workspace を持たずに `ATASK_DB` をそのまま使うスクリプトも止められません。
そのために次の節のやり方を使ってください。

### テスト・見本・スクショ

テスト・見本・スクショごとに一時の workspace を作り、すべての呼び出しでそれを使います。セッションの変数を引き継がないでください。
`ATASK_DB` は本物の DB を指し、`ATASK_THREAD` と `ATASK_ROLE` は見本の項目をセッションの thread に入れ、その役割の制限をかけます。

```sh
unset ATASK_DB ATASK_THREAD ATASK_ROLE
dir=$(mktemp -d)
atask init "$dir"
export ATASK_DB="$dir/.atask"     # か、呼び出しのたびに --db "$dir/.atask"
atask add 'sample item'
atask web --no-open               # スクショも同じ ATASK_DB で
```

Go のテストでは、プロセスの環境と cwd を読まず、`cli.Run` のように明示して渡してください。

## 環境変数

| 変数 | 意味 |
|------|------|
| `ATASK_DB` | workspace のディレクトリか DB のファイル（`--db` の次に見る） |
| `XDG_DATA_HOME` | 予備の workspace の場所（`$XDG_DATA_HOME/atask/`） |
| `HOME` | `XDG_DATA_HOME` の既定（`~/.local/share`）と、thread の規則で cwd を `~/…` と書くために使う |
| `ATASK_ROLE` | 動かしている役割。変数の名前は `[identity] role_env` で変えられる |
| `ATASK_THREAD` | 今の thread。変数の名前は `[thread] env` で変えられる |

## バックアップ

- その日の最初の書き込みの前に、DB を `backups/atask-<yyyyMMdd>.db` にコピーします。この形のコピーは新しい 14 個を残し、古いものは消します。
  コピーに失敗しても、警告を出して書き込みは続けます。
- `atask backup` は今すぐコピーします（`backups/atask-<yyyyMMdd-HHmmss>.db`）。これは消されません。

戻すときは、書き込んでいるものを止めてから、コピーを `atask.db` の場所に置きます（`atask.db-wal` と `atask.db-shm` も一緒に片付けます）。

## config.toml

このファイルはなくても動き、どのキーにも既定があります。`atask init` は、全部の行がコメントのファイルを置きます。
書かなかったキーは既定のままです。有効な設定は `atask config show` が出します。

全部のキーと既定:

| キー | 既定 | 意味 |
|------|------|------|
| `[identity] role_env` | `"ATASK_ROLE"` | 役割を持つ環境変数の名前。`""` にすると変数を読まない |
| `[identity] default_role` | `"human"` | その変数が無い・空のときの役割。空にはできない |
| `[thread] env` | `"ATASK_THREAD"` | 今の thread を持つ環境変数の名前。`""` にすると変数を読まない |
| `[[thread.rules]]` の `pattern`・`template` | 規則なし | cwd から thread 名を作る規則 |
| `[post] <名前> = { status = "…", assignee = "…" }` | 下の 6 つ | `atask post <名前>` が作るもの |
| `[status.<名前>]` の `kind`・`desc` | 組み込みの 5 つと、その説明 | `parked` として足すステータスと、`atask statuses` が出す説明 |
| `[policy] guard_labels` | `[]` | `guarded` の役割から項目を守るラベル |
| `[policy.roles.<役割>] deny` | `[]` | その役割に許さない操作 |
| `[policy.roles.<役割>] ask` | `""` | 拒否したときに hint として出す文 |
| `[policy.roles.<役割>] guarded` | `false` | その役割を `guard_labels` に従わせるか |
| `[labels]` `how_to_add`・`names`・`groups`・`deny` | `[labels]` なし: どのラベルも付けられる | 項目に付けてよいラベルと、それぞれの説明（何のための印か・誰が付けるか） |
| `[assignees]` `how_to_add`・`names`・`shapes` | `[assignees]` なし: どの名前も使え、すべてエージェント | 使ってよい担当者の名前。それぞれ人かエージェントかと、何のための名前かの説明つき |
| `[outbound] words`・`patterns`・`exempt_repos`・`skip_tools` | `[]` | エージェントのプラグインの outbound guard が読む。atask は [report](items.md#report) を書く前に `words` と `patterns` で調べる |
| `[outbound] always_words_file` | `""`（なし） | exempt の repo も含めてどこでも止める言葉を書いた手元のファイル。outbound guard と [report](items.md#report) の検査が読む |

既定をファイルに書くと、こうなります。

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"
# [[thread.rules]] はなし

[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting" }
request  = { status = "waiting" }
blocker  = { status = "waiting" }
done     = { status = "review" }

[status.open]
desc = "To do: the assignee moves it forward."
# … waiting・review・done・cancelled も 1 つずつ。parked のステータスはなし

[policy]
guard_labels = []
# [policy.roles.*] はなし: どの役割も何でもできる

# [labels] はなし: どのラベルも付けられる

# [assignees] はなし: どの担当者の名前も使え、すべてエージェントに数える
```

### `[identity]`

誰として動くかを決めます。役割は、`role_env` の環境変数の値です。その変数が無い・空のときは `default_role` です。役割は、

- そのコマンドが書くコメントの書き手として残り、
- `[policy.roles.<役割>]` を引くのに使われます（何ができるか。[役割と制限](roles.md)）。

役割はただの名前です。変数の値が本当かどうかは、誰も確かめません。

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "lead"       # ATASK_ROLE の無いシェルは lead として動く
```

### `[thread]`

`--thread` を書かなかったときの**今の thread** の決め方です（[項目](items.md#thread)）。先に `env` の変数、次に規則を見ます。

`[[thread.rules]]` の 1 つずつに、次の 2 つを書きます。

- `pattern`: cwd に当てる正規表現（Go / RE2 の書き方）。cwd は、ホームディレクトリを `~` と書いた形で比べます。`^` を付けなければ途中にも当たります。
- `template`: thread 名。`{名前}` は、pattern の名前つきグループ `(?P<名前>…)` に当たった文字列に置き換わります。

規則は書いた順に試し、当たって空でない名前になった最初のものを使います。

```toml
[thread]
env = "ATASK_THREAD"

# リポジトリ外の作業: ~/work/task/[yyyy-MM-dd/]<task>/… → task__<task>
[[thread.rules]]
pattern  = '^~/work/task/(?:\d{4}-\d{2}-\d{2}/)?(?P<task>[^/]+)'
template = "task__{task}"

# タスクごとの git worktree: ~/work/<repo>/<task>/… → <repo>__<task>
[[thread.rules]]
pattern  = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'
template = "{repo}__{task}"
```

### `[post]`

`atask post <名前>` が作るものです。この `status` と `assignee` の項目を作り、`<名前>` をラベルに付けます。

- `status` は必須です（`open` / `waiting` / `review` / `done` / `cancelled`、または `[status]` で足したステータス）。
- `assignee` は任意です（既定は空）。誰の番かを入れます。`assignee = "lead"` と書けば、`atask ls -a lead` がまとめ役の一覧になります。
- 名前はラベルとして使える形にします。`keep` は使えません。
- **`[post]` を書くと、既定の 6 つを丸ごと置き換えます。** 残したいプリセットは全部書きます。ファイルに書いた順が、名前の一覧と検索の順になります。
- ステータスが `waiting` / `review` のプリセットが「返事の要るもの」です。`awaiting` はその名前を出し、`counts` はそのラベルが付いた項目を数えます。

```toml
[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting", assignee = "lead" }
request  = { status = "waiting", assignee = "lead" }
blocker  = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }
note     = { status = "open" }      # 自分で足したもの: atask post note "…" は、ラベル note の open の項目を作る
```

### `[status]`

項目に付けられるステータスと、その説明です。ステータスの働きは[項目](items.md#ステータス)に書きました。

```toml
[status.open]                 # 組み込み: desc だけ
desc = "やること。担当者が進める"

[status.backlog]              # 足すもの: kind と desc
kind = "parked"
desc = "今はやらない。戻すときは atask edit <n> -s open"

[status.blocked]
kind = "parked"
desc = "ほかの項目が終わるのを待つ"
```

- **組み込み**の 5 つ（`open`・`waiting`・`review`・`done`・`cancelled`）はいつでもあり、`desc` だけを書けます。書かなければ
  atask の既定の説明を出します（[項目](items.md#ステータス)）。
- **足す**ステータスには `kind = "parked"`（今はこの種類だけ。置いておく: 終わっていない・返事待ちに数えない・ふだんの一覧に出ない）と
  `desc`（何のためのものか。誰が入れて誰が出すか）が要ります。
- 名前はラベルと同じ形です（1 語・40 文字まで・カンマなし・`-`・`+`・`@` で始めない）。`unfinished`・`closed`・`all` は
  `atask web` の絞り込みが使うので使えません。
- 足したステータスは、組み込みのあとにファイルの順で並びます（`atask statuses`・`atask web`・拒否したときの hint）。
- ファイルからステータスを外しても、その項目は変わりません。[config.toml から外したステータス](items.md#configtoml-から外したステータス)を見てください。

### `[policy]`

役割ごとの、してはいけないことです。全体は[役割と制限](roles.md)に書きました。キーは次のとおりです。

```toml
[policy]
guard_labels = ["feature"]      # このラベルが付いた項目を、guarded の役割から守る

[policy.roles.worker]
deny    = ["add", "cancel", "reopen"]   # 操作: add・post・edit・done・cancel・reopen・comment・keep-open・report。"*" は全部
ask     = "ask the lead"                # 拒否したときに hint として出す
guarded = true                          # guard_labels に従う
```

`[policy.roles.<役割>]` の節が無い役割は、何でもできます。

### `[labels]`

項目に付けてよいラベルを、それぞれの説明つきで決めます。どのラベルも「何のための印か」が分かるようにするためです。
`[labels]` を書かなければ、今までどおりどのラベルも付けられます。書くと、`add -l`・`edit -l`・`atask web` のラベルの追加で、
許されていないラベルを拒否します。検査とコマンドの動きは[項目](items.md#ラベル)と [`atask labels`](commands.md#labels) に書きました。

```toml
[labels]
# ラベルを拒否したときの hint の最後に出す、この環境での足し方
how_to_add = "repo と series は atask labels add <まとまり> <名前> -d '<説明>'。ほかのラベルは lead に頼む"

[labels.names]                      # 1 つずつ決めるラベル（めったに増えない）
kaizen  = { desc = "作業のやり方の改善メモ", by = "lead" }
release = { desc = "次の公開の範囲に入る", by = "designer" }

[[labels.groups]]                   # 同じ種類のラベルのまとまり。名前は atask labels add で登録する
name     = "repo"
desc     = "項目の対象の repo（owner/<名前>）"
by       = "lead・designer"
register = ["lead", "designer"]     # このまとまりに名前を登録できる役割

[[labels.groups]]
name     = "series"
desc     = "チケットのまとまり（設計書 1 つに 1 つ）"
by       = "designer"
register = ["designer", "lead"]

[labels.deny]                       # 拒否する。値は hint
backlog = "backlog はステータス: atask edit <n> -s backlog"
ready   = "項目は open のままにする"
```

付けてよいのは次のラベルです。

- `[labels.names]` のラベル
- `[[labels.groups]]` のまとまりに**登録した**名前（`atask labels add <まとまり> <名前> -d '<説明>'`。説明つきで DB に残る）
- atask が意味を持たせるラベル: `[post]` の名前・`guard_labels`・`keep`。一覧に書かなくても付けられ、atask の説明が付く。
  `[labels.names]` に書けば、その説明に置き換わる

`[labels.deny]` を先に見ます。deny のラベルは、値を hint にして拒否します。それ以外の一覧に無いラベルは、近い名前（打ち間違い）・
登録のコマンド（自分の役割がまとまりの `register` に入っているとき）・`how_to_add` を hint にして拒否します。

- `desc` は必須、`by`（誰が付けるか）は任意で、どちらも 1 行。まとまりは `name`・`desc`・空でない `register` が必須です。
  名前はラベルの形（40 文字までの 1 語。コンマなし。`-` `+` `@` で始めない）で書きます。
- パターンでは許しません。新しい repo や series は、まとまりの `register` の役割が、説明つきで `atask labels add` を 1 回打って足します。
- `[labels]` からラベルを外しても、そのラベルの付いた項目は変わりません（ラベルは残り、`ls -l` で見つかり、`--unlabel` で外せます）。
  `atask labels --prune` がそうしたラベルを一覧にし、`--apply` で全部の項目から外します。

### `[assignees]`

項目が誰の番かを決めます。担当者は、いま番が回っている人です。ただ置いてある項目に担当者はいません
（[項目](items.md#担当者)）。`[assignees]` は、使ってよい名前を、**人**（person）か**エージェント**（agent）の別と、何のための
名前かの説明つきで書きます。書かなければ、今までどおりどの名前も使え、担当者はすべてエージェントに数えます。

```toml
[assignees]
# 名前を拒否したときの hint の最後に出す、ここでの名前の足し方
how_to_add = "ask the coordinator to add the name to [assignees] in config.toml"

[assignees.names]                   # 1 つずつ決める名前
user = { kind = "person", desc = "The human: does it (open) or answers it (waiting, review)" }
lead = { kind = "agent",  desc = "The coordinator: answers, checks and hands out work" }

[[assignees.shapes]]                # 部品でできた名前
shape = "worker:{repo}/{task}"      # {part}: "/" と空白以外の 1 文字以上
kind  = "agent"
desc  = "A worker session that has the item in hand"
```

- `kind` は `"person"` か `"agent"`（既定）です。[`atask board`](commands.md#board) は人の項目を「Waiting for people」に
  まとめ、[`atask ls --who`](commands.md#ls) は kind で絞り込み、`atask web` は人がいれば Now で開きます。
- **まとめ役**（[`atask web`](commands.md#web) の Map が、open の項目を進行中と分けて出す相手）は、決めた名前のエージェントのうち、
  [`[post]`](#post) が報告を送る先です。[post] に 1 人もいなければ、kind が agent の shape があるときは決めた名前のエージェント全員、
  無いときはだれでもありません。
- `desc` は必須で、1 行です。名前は、タブを含まない 1 行で、空でなく、両端に空白がないものです。shape の `{part}` は、
  英字・数字・`_`・`-` の名前で、`/` と空白以外の 1 文字以上に当てはまります。`worker:{repo}/{task}` は `worker:atask/board` を
  許し、`worker:a/b/c` と `worker:a b/c` は許しません。決めた名前は shape より先に見ます（両方に当てはまるときは、kind を決めます）。
  同じ shape を 2 回書くとエラーです。
- `names` も `shapes` もない `[assignees]` はエラーです（使える名前がなくなる）。どの名前も許すには、表ごと消します。

止めるもの:

- `add -a` と `edit -a` に、決めた名前でも shape に当てはまる名前でもないものを渡したとき: 終了コード 1。hint に、近い名前（打ち間違い）、
  許す名前と shape、`-a "" clears the assignee`、`how_to_add` を出します。`-a ""` はいつでも許します。
- `assignee` が許されない名前の `[post]` のプリセット: 設定を読むときに拒否します。

項目がすでに持っている名前は調べません。そうした項目のほかの変更（ステータス・ラベルなど）はそのまま通り、調べるのは `-a` だけです。
`atask assignees` は、使われているのに許されていない名前を一覧にし、`atask assignees rename <from> <to> --apply` は
その項目に許された名前を付け直します。この検査は `[policy]` の役割とは関係ありません。

### `[outbound]`

atask は [report](items.md#report) を書く前に、`words`・`patterns` と always_words_file の言葉で調べます。Claude Code のプラグインの outbound guard は `atask config show --format json`
から読み、外のサービス（GitHub・メール・ドキュメント・ほかのタスク管理）に出る文にローカルの作業情報が入らないように
します。項目番号・`#N`・thread 名・`[post]` の書式はプラグインが自分で見分けます。ここには自分だけが知っている言葉を足します。

```toml
[outbound]
words        = ["~/work/", "_notes/"]   # 止める文字列（大文字小文字を区別しない）
patterns     = ['kaizen *#?[0-9]+']     # 止める正規表現（POSIX の ERE としても読める形。(?i)・\d・\b・先読みは使えない）
exempt_repos = ["me/handbook"]          # この運用そのものを扱う owner/repo。項目番号だけ見る
skip_tools   = ['^mcp__playwright__']   # 見ないツール名（正規表現）
always_words_file = "~/.config/atask/outbound-always.txt"   # どの repo でも止める言葉（下を参照）
```

guard は、`git commit`・`git push` でファイルに新しく入る項目番号も、どの repo でも（exempt_repos でも）止めます。
この節の設定では変わりません。例として番号の形を書くときの書き方はプラグインの README にあります。

#### どこでも止める言葉: `always_words_file`

個人名のように、`exempt_repos` の repo にも出してはいけない言葉があります。それは手元のファイルに書き、設定にはファイルの
場所だけを書きます。一覧が設定にも、設定を共有する repo にも入りません。

```text
# 1 行に 1 つ。空行と # で始まる行は読み飛ばす
Jane Example
例野花子
```

- 場所は絶対パスか `~/` で始まるパスです（それ以外は設定の書き間違い）。ファイルが無い・読めないときは何も変わりません。
- 文のどこにあっても（長い語の一部でも）見つけます。ASCII の大文字小文字は区別しません。全角の英数字・記号（`Ｊａｎｅ`）は、
  ファイルの側も文の側も半角として読みます。かな・漢字は書いたとおりに比べます。ファイルの各行の前後の空白は落とします。
- guard が見るものすべて（PR・issue・コメント・コミットのメッセージ・`git push`・`curl`・`mcp__` のツール・Web 検索・Artifact）で、
  どの repo でも（`exempt_repos` でも）止めます。`skip_tools` のツールは今までどおり見ません。ファイルの中身
  （`git commit` で入るもの）は見ません。
- 止めたときの文には、言葉そのものではなくファイルの行番号を出します（`word from the file of [outbound] always_words_file …: line 2`）。
  言葉がログや、この文を引いた報告に残りません。
- `atask report` も同じファイルで調べます。

## 書き間違い

使えない設定があると、設定を読むコマンドはすべて終了コード 1 で止まります（`atask help` と `atask version` は動きます）。

```console
$ atask --db ~/cfg/typo-op config show
atask: config: /home/you/cfg/typo-op/config.toml: policy.roles.worker.deny: unknown operation "edti" (known: add, post, edit, done, cancel, reopen, comment, keep-open, report, *)
  hint: fix the file or remove it to use the defaults
```

| 間違い | 出る内容（`config: <ファイル>:` のあと） |
|--------|------------------------------------------|
| TOML として読めない | パーサーのメッセージ |
| `deny` に知らない名前 | `policy.roles.<role>.deny: unknown operation "…" (known: …)` |
| プリセットの status が無い・知らない値 | `post.<name>: status must be one of open, waiting, review, done, cancelled (got "…")`（足したステータスも一覧に出る） |
| 組み込みのステータスに `kind` | `status.open: a built-in status takes only desc (remove kind)` |
| 足すステータスに `kind` が無い・`parked` 以外・`desc` が無い | `status.<name>: kind is required (kind = "parked")`、`status.<name>: unknown kind "…" (known: parked)`、`status.<name>: desc is required (what the status is for)` |
| ステータスの名前がラベルの形でない、`unfinished`・`closed`・`all` | `status.<name>: a status is named like a label: …`、`status.all: "all" is reserved (atask web filters by unfinished, closed, all)` |
| プリセットの名前が `keep` | `post.keep: the label "keep" is reserved for keep-open` |
| プリセットの名前や守るラベルが、ラベルとして使えない形 | `post: the name is used as a label: …`、`policy.guard_labels: label "…" must not contain spaces or commas` |
| 規則に `pattern` か `template` が無い、正規表現が誤り | `thread.rules[<i>]: …` |
| template の `{名前}` に当たるグループが pattern に無い | `thread.rules[<i>]: template refers to {name}, which is not a named group in the pattern` |
| `default_role = ""` | `identity.default_role must not be empty` |
| `desc` の無いラベル、`names` と `deny` の両方にあるラベル | `labels.names.<名前>: desc (what the label is for) is required`、`labels: "<名前>" is in both labels.names and labels.deny` |
| `name`・`desc`・`register` の無いまとまり、空の役割名、同じまとまりの 2 回目 | `labels.groups[<i>]: name is required`、`labels.groups.<名前>: register is required (…)`、`labels.groups.<名前>: register has an empty role`、`labels.groups.<名前>: the group is defined twice` |
| `[post]` の名前・守るラベル・`keep` を `deny` に書いた | `labels.deny.<名前>: the label is a [post] name, so it cannot be denied`（`in policy.guard_labels`・`used by keep-open`） |
| 空白だけの言葉、正規表現の誤り、`(?i)`・`\d` を使った正規表現、owner/repo でない repo | `outbound.<キー>[<i>]: …` |
| 絶対パスでも `~/` で始まるのでもない `always_words_file` | `outbound.always_words_file: must be an absolute path or start with ~/ (got "…")` |

**止めずに警告する間違い:** atask の知らない節とキーは読み飛ばし、どのコマンドも stderr に
`atask: warning: <file>: unknown config key "policy.role.worker" is ignored` を出します（終了コードは変わらないので、今ある設定は壊れません）。
`[policy.role.worker]`（正しくは `roles`）や `defaultrole = "lead"` と書いても何も変わらず、その役割は制限なしになるので警告します。
古い atask の節（`[ticket]`・`[history]`・`[import]`・`[messages]`・`[inbox]`）は報告しません。設定してある役割に近い名前（1〜2 文字違い）も警告します。
`ATASK_ROLE=wroker` なら `role "wroker" is not in [policy.roles], so it has no limits; did you mean "worker"?` と出ます。
ほかの未記載の役割（まとめ役）は普通のことなので何も出しません。ファイルを直したら `atask config show` を見て、
役割ごとに、拒否されるはずのコマンドを 1 つ試してください。

## 古い atask 向けに書いた設定

2026 年 12 月より前の atask 向けに書いた設定は、次の 1 版だけ読めます。

- `[inbox] kinds = [{ name = "…", awaits_reply = true }, …]` は、`[post]` が無いときに `[post]` として読みます。
  返事の要る kind は `waiting`（`done` という kind は `review`）、それ以外は `done` になります。
- `deny` の前の名前は読み替えます: `entry.post` → `post`、`entry.resolve`・`entry.close` → `done`、`entry.reopen` → `reopen`、
  `entry.*` → `post`・`done`・`reopen`、`thread.keep-open`・`thread.*` → `keep-open`、`todo.add` → `add`、`todo.set` → `edit`、
  `todo.done` → `done`、`todo.cancel`・`todo.merge` → `cancel`、`todo.*` → `add`・`edit`・`done`・`cancel`・`reopen`。
  `ticket.` で始まる名前は無視します。
- `[ticket]`・`[history]`・`[import]`・`[messages]` の節は読み飛ばします。

`atask config show` は、今の形に直した結果を出します。

```console
$ cat ~/cfg/legacy/config.toml
[inbox]
kinds = [
  { name = "question", awaits_reply = true },
  { name = "done", awaits_reply = true },
  { name = "note", awaits_reply = false },
]
[policy.roles.worker]
deny = ["todo.*", "entry.resolve", "ticket.status", "thread.keep-open"]
[ticket]
dir = "tickets"
$ atask --db ~/cfg/legacy config show
workspace: ~/cfg/legacy (found by flag)
database:  ~/cfg/legacy/atask.db
config:    ~/cfg/legacy/config.toml
role:      human
thread:    (none)

[identity]
role_env = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"

[post]
question = { status = "waiting" }
done = { status = "review" }
note = { status = "done" }

[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen", "keep-open"]
```
