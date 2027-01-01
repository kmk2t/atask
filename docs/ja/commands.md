# コマンド

[English](../en/commands.md) · ほかのページ: [項目](items.md) · [設定](configuration.md) ·
[役割と制限](roles.md) · [複数のセッションで使う](workflow.md) · [スクリプトから使う](scripting.md)

atask の全コマンドと全フラグです。このページの出力は、新しい workspace（`~/work`）で、ここに書いた順に実行したものです。

- [共通の決まり](#共通の決まり)
- ふだん使うもの: [add](#add) · [ls](#ls) · [board](#board) · [show](#show) · [edit](#edit) · [done](#done) · [cancel](#cancel) ·
  [reopen](#reopen) · [comment](#comment) · [report](#report)
- セッション間のやりとり: [post](#post) · [keep-open](#keep-open)
- そのほか: [web](#web) · [init](#init) · [config show](#config-show) · [statuses](#statuses) · [labels](#labels) · [assignees](#assignees) · [backup](#backup) · [migrate](#migrate) ·
  [awaiting](#awaiting) · [counts](#counts) · [open-count](#open-count) · [keep](#keep) ·
  [version](#version) · [help](#help)
- [古いコマンド名](#古いコマンド名)

## 共通の決まり

| | |
|---|---|
| 全体のフラグ | `--db <path>`（DB のファイルか workspace のディレクトリ。[設定](configuration.md#置き場)）と `--format text\|tsv\|json`（既定は `text`。[スクリプトから使う](scripting.md)）。どちらもコマンド名の前にも後ろにも書けます。 |
| フラグの位置 | どこでも（引数の前・間・後ろ）。`--` から後ろはフラグとして読みません。`-` で始まる題名は `atask add -- "-v フラグの説明を足す"` と書きます。 |
| 短い名前と長い名前 | `-b` = `--body`、`-s` = `--status`、`-a` = `--assignee`、`-p` = `--priority`、`-l` = `--label`、`-m` = `--note`。ヘルプには短い名前だけが出ます。 |
| 項目の番号 | `atask-12` でも `12` でも（古い書き方の `#12` も、移るまでの間は読みます）。人が読む出力（`show`・`ls`・エラーと hint・ヘルプ・`atask web`）は `atask-12` と書きます。GitHub の PR・issue の番号（`#12`）と取り違えないためです。スクリプトが読む出力（書き込みが出す番号・`tsv`・`json`・`awaiting`）は数字のままです。項目を変えるコマンドは、番号を 1 つだけ取ります（[`done`](#done) と [`cancel`](#cancel) は複数取れます）。たくさんの項目をまとめて変えるのは、[`labels merge` と `labels --prune`](#labels) のラベルの整理と、[`assignees rename`](#assignees) の担当者の付け直しだけです（`--apply` を付けたとき）。 |
| 書き込みが出すもの | 項目の番号を 1 行（`--format json` では `{"id": 12}`）。 |
| ヘルプ | `atask help`（または `atask` だけ）でコマンドの一覧、`atask <コマンド> -h` でそのコマンドの書式・要約・フラグ。 |
| エラー | stderr に `atask: <内容>` と `  hint: <直し方>` の 2 行。[終了コード](scripting.md#終了コード)は 1〜4。 |
| 誰として動くか | 役割。`[identity] role_env` の環境変数（既定 `ATASK_ROLE`）の値、なければ `default_role`（既定 `human`）。コメントの書き手として残り、[policy](roles.md) で何ができるかが決まります。 |

## add

項目を足して、番号を出します。

```
atask add <title> [-b <text>|--body-file <path|->] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]']
```

| フラグ | 意味 | 既定 |
|--------|------|------|
| `<title>` | 題名。1 行。空にはできない | 必須 |
| `-b`、`--body <text>` | 説明 | 空 |
| `--body-file <path\|->` | 説明をファイルから読む。`-` は stdin。末尾の改行は落とす。`-b` とは一緒に使えない | |
| `-s`、`--status <status>` | `open` / `waiting` / `review` / `done` / `cancelled`、または config.toml の `[status]` で足したステータス（[statuses](#statuses)） | `open` |
| `-a`、`--assignee <who>` | 担当者（今だれの番か）。タブを含まない 1 行なら何でも | 空 |
| `-p`、`--priority <n>` | 優先度。1 以上で、小さいほど上。`0` は「なし」 | `0` |
| `-l`、`--label <a,b>` | ラベル。コンマで区切るか、フラグを繰り返す | なし |
| `--thread <name>` | どの作業（thread）のものか | なし |
| `--due <day>` | [期日](items.md#期日)。`yyyy-MM-dd` | なし |
| `--link '<url>'`、`--link '<url> <名前>'` | [リンク](items.md#リンク)。http か https のアドレスと、付けたければ空白のあとに短い名前。何本も付けるときはフラグを繰り返す（コンマは URL か名前の一部として読む） | なし |

`add` は**今の thread を使いません**。thread が付くのは `--thread` を書いたときだけです（セッションの thread に項目を作るのは `post`）。

```console
$ atask add "リリースノートを書く" -l docs -a alice -p 1
1
$ atask add "CI のイメージを更新" -a bob
2
$ atask add "README の誤字を直す" -b "v1.2 の変更点をまとめる" -s waiting -a alice -p 2 -l docs,small --thread web__readme
3
$ printf '%s\n' "- 対象: v1.2
- 締め切り: 金曜" | atask add "v1.2 の変更点をまとめる" --body-file - --label docs --label release
4
$ atask add -- "-v フラグの説明を足す"
5
$ atask add "リリースノートを書く" --format json
{
  "id": 6
}
```

終了コード 1 で断るもの: 空か複数行の題名、知らないステータス、負の優先度、`-b` と `--body-file` の両方、
ラベルが空・空白やコンマを含む・`-` `+` `@` で始まる・40 文字を超える、日付でない期日、http・https でないリンクと、
ユーザー名やパスワードの入ったリンク。

```console
$ atask add x -s finished
atask: unknown status "finished"
  hint: statuses: open, waiting, review, done, cancelled (see: atask statuses)
$ atask add x -l 'two words'
atask: label "two words" must not contain spaces or commas
  hint: a label is one word like docs or review; give several as a,b or repeat the flag
$ atask add x --due 2026-02-30
atask: bad due date "2026-02-30"
  hint: write the day as yyyy-MM-dd; "" takes it off
$ atask add x --link 'javascript:alert(1)'
atask: link "javascript:alert(1)" is not an http or https URL
  hint: give an http or https address, then a name if you like: 'https://example.com/pull/5 PR 5'
```

## ls

項目を 1 行ずつ出します。フラグなしでは、終わっていない項目（`open`・`waiting`・`review`）を、thread を問わずすべて出します。

```
atask ls [-s <status,…>] [-a <who>|--who people|agents|nobody] [-l a,b] [--thread <name>|--mine] [--all|--closed] [--since <day>] [--grep <text>] [--due-by <day>] [--sort due]
```

| フラグ | 出すもの |
|--------|----------|
| `-s`、`--status <a,b>` | このステータスのどれかの項目。書くと、既定と `--all` / `--closed` より優先される。1 語の名前ならどれでも受ける（config.toml から外したステータスも）。設定に無い名前は stderr に `atask: warning: status "…" is not in config.toml (see: atask statuses)` を出す（終了コードは 0） |
| `-a`、`--assignee <who>` | 担当者がこれと完全に一致する項目。`-a ""` は担当者のない項目 |
| `--who people\|agents\|nobody` | 担当者が人（[`[assignees]`](configuration.md#assignees) の `kind = "person"` の名前か形）の項目、それ以外（エージェント）の項目、担当者のいない項目。`-a` とは一緒に使えない。`[assignees]` がないときは人がいないので、`people` は何も出さない |
| `-l`、`--label <a,b>` | 書いたラベルを**全部**持つ項目 |
| `--thread <name>` | この thread の項目を番号順に |
| `--mine` | 今の thread（`ATASK_THREAD` か cwd から決まる）の項目を番号順に。`--thread` とは一緒に使えない |
| `--all` | 終わった項目も |
| `--closed` | 終わった項目（`done`・`cancelled`）だけ。`--all` とは一緒に使えない |
| `--since <day>` | この時刻以降に更新された項目。`yyyy-MM-dd` か、ISO 8601（`2026-11-30T09:00`、`2026-11-30T09:00:00`、`2026-11-30T09:00:00+09:00`） |
| `--grep <text>` | 題名・説明・report・リンクのどれかにこの文字列がある項目（ASCII の大文字小文字は区別しない） |
| `--due-by <day>` | 期日がこの日（`yyyy-MM-dd` か `today`）までの項目。期日を過ぎたものも入る |

| フラグ | 並び |
|--------|------|
| `--sort due` | 期日の早い順。期日のない項目は最後。同じ日の中は下の並び。`--thread` / `--mine` のときも効く |

絞り込みは「かつ」で重なります。

**並び**: 優先度（小さい数が先。付いていないものは最後）→ 更新の新しい順。`--thread` / `--mine` のときは番号順（やりとりの順に読めます）。
期日が付いていてもこの並びは変わりません（変えるのは `--sort due`）。

**1 行の形**は `atask-<番号>  P<優先度>  [ステータス]  題名  +ラベル…  due:<期日>  @担当  (thread)`。`P…` と `due:` は優先度・期日が
あるときだけ、`[ステータス]` は `open` でないときだけ、`(thread)` は 1 つの thread に絞っていないときだけ出ます。リンクは出ません（`show` で出ます）。60 文字を超える題名は切って `…` を付けます。

```console
$ atask ls
atask-1    P1 リリースノートを書く +docs @alice
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
atask-6       リリースノートを書く
atask-5       -v フラグの説明を足す
atask-4       v1.2 の変更点をまとめる +docs +release
atask-2       CI のイメージを更新 @bob
$ atask ls -s waiting,review
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
$ atask ls -a alice
atask-1    P1 リリースノートを書く +docs @alice
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
$ atask ls -a ''
atask-6       リリースノートを書く
atask-5       -v フラグの説明を足す
atask-4       v1.2 の変更点をまとめる +docs +release
$ atask ls -l docs,small
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
$ atask ls --thread web__readme
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice
$ atask ls --grep v1.2
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
atask-4       v1.2 の変更点をまとめる +docs +release
```

期日の来ているものを出す例（期日の付いた項目がある一覧で）:

```console
$ atask ls --due-by today --sort due
atask-3       上限が戻ったか見直す due:2026-12-30
atask-2       アンケートに答える due:2027-01-01 @alice
```

`--format tsv` はタブ区切りの 12 列（`id status priority title assignee labels thread created_at updated_at closed_at due links`）、
`--format json` は項目の配列で、`body` も持ちます。

```console
$ atask ls --format tsv -a alice
1	open	1	リリースノートを書く	alice	docs		2026-11-30T19:33:36+09:00	2026-11-30T19:33:36+09:00			
3	waiting	2	README の誤字を直す	alice	docs,small	web__readme	2026-11-30T19:33:36+09:00	2026-11-30T19:33:36+09:00			
$ atask ls --format json -a bob
[
  {
    "id": 2,
    "status": "open",
    "priority": 0,
    "title": "CI のイメージを更新",
    "assignee": "bob",
    "labels": [],
    "thread": "",
    "due": "",
    "links": [],
    "created_at": "2026-11-30T19:33:36+09:00",
    "updated_at": "2026-11-30T19:33:36+09:00",
    "closed_at": null,
    "body": "",
    "report": ""
  }
]
```

当てはまるものがなければ、何も出さずに終了コード 0 です。thread が決まらない場所での `--mine` はエラーになります。

```console
$ atask ls --mine
atask: cannot tell which thread to use in ~/work
  hint: pass --thread <name>, set ATASK_THREAD, or add a [[thread.rules]] entry to config.toml that matches this directory
```

## board

終わっていない項目を、誰の番かで分けて出します。節ごとに担当者別です。担当者は、いま番が回っている人です
（[項目](items.md#担当者)）。どの名前が人かは [`[assignees]`](configuration.md#assignees) で決まります。

```
atask board [-l a,b] [--all]
```

| フラグ | 意味 |
|--------|------|
| `-l`、`--label <a,b>` | 書いたラベルを全部持つ項目だけ |
| `--all` | 担当者のいない open の項目も出す（text のとき。tsv と json は常に出す） |

| 節 | 入るもの |
|----|----------|
| Waiting for people | 人が担当者の項目: open（やること）・waiting（返事）・review（確かめる） |
| Waiting for an answer or a check | エージェントが担当者か、まだ担当者のいない `waiting` と `review` の項目 |
| In progress | エージェントが担当者の `open` の項目 |
| Not assigned | 担当者のいない `open` の項目: 数だけ（`--all` で出す） |
| Put aside | parked のステータスの項目: ステータスごとの数だけ |

担当者は、`[assignees]` に書いた人の順、次にそのほかの名前（名前順）、最後に担当者なしの順に並びます。1 人の項目は
`atask ls` の順です。人の名前には `[person]`、`[assignees]` が許さない名前には `[not in [assignees]]` が付きます。
`[assignees]` に人がいないときは、「Waiting for people」にそう 1 行で出し、担当者のいる項目はすべてエージェントのものに
数えます。次の出力はテストの記録 `internal/cli/testdata/board.golden` のものです。

```console
$ atask board
## Waiting for people: 3
  bob [person]: 1
    atask-12      [review] Check the docs
  alice [person]: 2
    atask-2    P1 [waiting] Which name?
    atask-1       Try it on the phone
## Waiting for an answer or a check: 3
  lead: 2
    atask-4       [review] Merged the fix +done (w1)
    atask-3       [waiting] May I drop the old flag? +question (w1)
  (nobody): 1
    atask-10      [waiting] A question nobody owns
## In progress: 3
  lead: 1
    atask-6       Plan the next release
  session:old [not in [assignees]]: 1
    atask-13      Old session name
  worker:parser: 1
    atask-5       Write the parser +feature (w1)
## Not assigned: 1 (open items nobody has taken yet; --all lists them)
## Put aside: backlog 1, blocked 1 (atask ls -s backlog,blocked)
```

`--format tsv` は項目ごとに 1 行です。節（`people`・`answers`・`progress`・`not-assigned`）、担当者、そのあとに
`atask ls --format tsv` の 12 列が続きます。`--format json` は `{"people", "sections", "not_assigned", "parked"}` です。
`sections` は `{"key", "title", "desc", "count", "groups"}`、groups の 1 つは `{"assignee", "person", "allowed", "items"}`、
項目は `atask ls --format json` のフィールドから `body` と `report` を除いたものです。[`atask web`](#web) の Now も同じ board から
作ります（`GET /api/board`）。

## show

1 件の全部（フィールド・説明・コメントを古い順に）を出します。

```
atask show <n>
```

```console
$ atask show 3
atask-3 [waiting] README の誤字を直す
assignee: alice
priority: 2
labels:   docs, small
thread:   web__readme
created:  2026-11-30T19:33:36+09:00
updated:  2026-11-30T19:33:36+09:00

v1.2 の変更点をまとめる
```

空のフィールド（`assignee`・`priority`・`labels`・`thread`・`due`・`link`・`closed`）の行は出ません。リンクは 1 本ずつ `link:` の行に、URL・名前の順で出ます。[report](#report) があれば、説明のあとに
`-- report` の見出しで出ます。コメントは `-- <役割>, <時刻>` と本文で続きます（例は [comment](#comment) と [done](#done)）。
`--format tsv` は 1 行（`ls` の最初の 10 列 + `body` + `report` + `due` + `links`。コメントは出ない）、`--format json` は `body`・`report` と `comments`
（`id`・`author`・`body`・`created_at` の配列）を持つ項目です（[スクリプトから使う](scripting.md#show)）。

ない番号は終了コード 2 です。

```console
$ atask show 999
atask: item atask-999 not found
  hint: list items with: atask ls --all
```

## edit

1 件を直します。フラグで書いたものだけが変わります。

```
atask edit <n> [--title …] [-b …|--body-file …] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--unlabel a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]'] [--unlink <url>]
```

| フラグ | 変えるもの |
|--------|------------|
| `--title <text>` | 題名 |
| `-b`、`--body <text>` / `--body-file <path\|->` | 説明。**丸ごと置き換える**（先に `show` で見る）。`-b ""` で空にする |
| `-s`、`--status <status>` | ステータス（組み込みの 5 つか、config.toml の `[status]` で足したもの）。要る許可は下 |
| `-a`、`--assignee <who>` | 担当者。`-a ""` で空にする |
| `-p`、`--priority <n>` | 優先度。`-p 0` で外す |
| `-l`、`--label <a,b>` | **足す**ラベル（ほかのラベルは残る） |
| `--unlabel <a,b>` | 外すラベル。付いていないものは無視する |
| `--thread <name>` | thread。`--thread ""` で thread から外す |
| `--due <day>` | [期日](items.md#期日)。`yyyy-MM-dd`。`--due ""` で外す |
| `--link '<url>'`、`--link '<url> <名前>'` | **足す**[リンク](items.md#リンク)（ほかのリンクは残る）。何本も足すときはフラグを繰り返す。もう付いている URL は、位置はそのままで、名前を書いたときだけ名前が変わる |
| `--unlink <url>` | 外すリンクの URL。何本も外すときはフラグを繰り返す。付いていないものは無視する |

- フラグが 1 つも無いとエラー（`nothing to change`、終了コード 1）。
- 今の値と同じなら何も書きません（更新日時も動かない）。番号は出ます。
- 終わった項目も直せます。
- `-s` でステータスを変えるときは、代わりになるコマンドの許可も要ります。`-s done` は `done`、`-s cancelled` は `cancel`、
  `done` / `cancelled` の項目をほかのステータスにするのは `reopen`（[役割と制限](roles.md)）。`done -m`・`cancel -m` と違い、`edit -s` はコメントを残しません。
- config.toml から外したステータスの項目も、ほかの欄（担当者・ラベルなど）を変えられ、設定にあるステータスへ変えられます。
  設定に無いステータスへの `-s` は終了コード 1 で拒否します（[項目](items.md#configtoml-から外したステータス)）。

```console
$ atask edit 1 -s waiting -a bob
1
$ atask edit 1 --title "リリースノートを書く (v1.2)" -p 3 -l release --unlabel docs --thread web__release
1
$ atask show 1
atask-1 [waiting] リリースノートを書く (v1.2)
assignee: bob
priority: 3
labels:   release
thread:   web__release
created:  2026-11-30T19:33:36+09:00
updated:  2026-11-30T19:33:37+09:00
$ atask edit 1 -a '' -p 0 --thread ''
1
$ atask edit 1
atask: nothing to change: give at least one of --title, -b, -s, -a, -p, -l, --unlabel, --thread, --due, --link, --unlink
  hint: run `atask edit -h` for usage
```

別の項目での、期日とリンクの例:

```console
$ atask add "パーサーのライブラリを更新" --due 2027-01-08 --link 'https://github.com/example/web/pull/19 PR 19'
1
$ atask edit 1 --due 2027-01-15 --link https://github.com/example/web/actions/runs/1
1
$ atask show 1
atask-1 [open] パーサーのライブラリを更新
due:      2027-01-15
link:     https://github.com/example/web/pull/19 PR 19
link:     https://github.com/example/web/actions/runs/1
created:  2027-01-01T12:40:00+09:00
updated:  2027-01-01T12:40:00+09:00
$ atask edit 1 --due '' --unlink https://github.com/example/web/pull/19
1
```

## done

1 件を終わらせます。ステータスが `done` になり、閉じた日時が入ります。

```
atask done <n>... [-m <note>]
```

| フラグ | 意味 |
|--------|------|
| `-m`、`--note <text>` | メモ。動かしている役割のコメントとして残る。書かなくてもよい |

- すでに `done` の項目には何もしません。**メモも書かれません**。それでも成功します（終了コード 0）。
- `cancelled` の項目は `done` になります。

```console
$ atask done 1 -m "公開した"
1
$ atask show 1
atask-1 [done] リリースノートを書く (v1.2)
labels:   release
created:  2026-11-30T19:33:36+09:00
updated:  2026-11-30T19:33:37+09:00
closed:   2026-11-30T19:33:37+09:00

-- human, 2026-11-30T19:33:37+09:00
下書きは docs/notes.md

-- human, 2026-11-30T19:33:37+09:00
- 対象: v1.2
- 締め切り: 金曜

-- human, 2026-11-30T19:33:37+09:00
公開した
```

（はじめの 2 つは、終わらせる前に [comment](#comment) で足したコメントです。）

番号を複数渡すと、同じメモを各項目に残して、1 件ずつ閉じます（書き込みは項目ごと。同じ番号を 2 回渡しても 1 回です）。
閉じた項目の番号を 1 行ずつ出します。失敗した項目（無い・policy で拒否）は stderr に理由を出して、残りは続けます。
最後の行に閉じられなかった番号を出し、終了コードは最初の失敗のものです。項目番号でない語があるときは、何も書かずに止まります。

```console
$ atask done 3 99 4 -m "マージした"
3
atask: atask-99: item atask-99 not found
  hint: list items with: atask ls --all
atask: not closed: atask-99 (1 of 3)
4
```

[`cancel`](#cancel) も同じ形で番号を複数取れます。

## cancel

1 件を「やめた」として閉じます。ステータスが `cancelled` になります。理由は必須で、コメントとして残ります。

```
atask cancel <n>... -m <reason>
```

| フラグ | 意味 |
|--------|------|
| `-m`、`--note <text>` | 理由。必須 |

すでに `cancelled` の項目には何もしません。`done` の項目は `cancelled` になります。

```console
$ atask cancel 2
atask: cancel needs a reason
  hint: say why: atask cancel 2 -m "<reason>"
$ atask cancel 2 -m "不要になった"
2
```

## reopen

`done` / `cancelled` の項目を `open` に戻し、閉じた日時を消します。フラグはありません。終わっていない項目には何もしません
（何も書かず、終了コード 0）。コメントは残ります。

```
atask reopen <n>
```

```console
$ atask reopen 2
2
```

終わった項目を、`open` 以外のステータスへ直接戻すのは `atask edit <n> -s waiting` です（`reopen` の許可も要ります）。

## comment

項目にコメント（返事・経過のメモ）を足します。コメントには書いた役割と時刻が残り、項目の更新日時が動きます。
終わった項目にも書けます。コメントは直すことも消すこともできません。

```
atask comment <n> <text>
atask comment <n> --body-file <path|->
```

| フラグ | 意味 |
|--------|------|
| `--body-file <path\|->` | コメントをファイルから読む。`-` は stdin（`<text>` の代わり） |

```console
$ atask comment 1 "下書きは docs/notes.md"
1
$ printf '%s\n' "- 対象: v1.2
- 締め切り: 金曜" | atask comment 1 --body-file -
1
$ atask comment 1 ''
atask: comment must not be empty
  hint: give the text: atask comment <n> "<text>" or --body-file <path|->
```

出る番号は項目の番号です。

## report

項目の report（何をしたか・分かったこと。PR・Release・Actions の run・調べたこと）を見る・末尾に足す・置き換えます。report は、
GitHub の PR・issue の背景などに**そのまま外に出せる形**で書きます。説明は「何をするか」、コメントは「やりとり」、report は
「何をしたか」です（[項目](items.md#report)）。

```
atask report <n>                                     # 見る（空なら何も出さない）
atask report <n> <text> | --body-file <path|->       # 末尾に足す
atask report <n> --replace <text> | --body-file …    # 置き換える（"" で消す）
```

| フラグ | 意味 |
|--------|------|
| `--body-file <path\|->` | 文をファイルから読む。`-` は stdin（`<text>` の代わり） |
| `--replace` | 末尾に足す代わりに、report を文で置き換える。空の文で消す |

足した文は、前の report との間に空行を 1 つはさんで末尾に付きます。複数のセッションや人が同じ report に書いても、消し合いません。
項目の更新日時が動きます。終わった項目にも書けます。

```console
$ atask report 1 "フォームを作った。
- PR: https://github.com/example/web/pull/19"
1
$ echo "分かったこと: セッションの期限は 30 日。" | atask report 1 --body-file -
1
$ atask report 1
フォームを作った。
- PR: https://github.com/example/web/pull/19

分かったこと: セッションの期限は 30 日。
```

書く前に、report の全文をエージェントのプラグインの outbound guard と同じ規則で調べ、ローカルの作業の情報があれば書かずに拒否します
（終了コード 1）。

- atask の項目番号（`atask-12`・`atask #12`）
- `#` と数字（桁を問わない）。report には宛先の repo が無いので、GitHub の PR・issue は URL で書く
- 項目の thread と、書く人の thread（`web__login` のような複合の名前）
- 報告の書式（`[done]` など `[post]` の名前を角かっこで）
- [`[outbound]`](configuration.md#outbound) の words と patterns、always_words_file の言葉（止めたときの文には言葉ではなくファイルの行番号を出す）

```console
$ atask report 1 "PR #19 merged"
atask: the report of item atask-1 would carry local work information, so it could not go outside as it is; nothing was written. Rewrite it and run again (do not work around this check):
- #number: "#19" -> write a GitHub issue or pull request as its URL (https://github.com/<owner>/<repo>/pull/<n>); remove atask item numbers
  hint: keep what only this workspace knows in a comment (atask comment) or the description
```

前からある report だけが当たるとき（書いたあとに `[outbound]` の言葉が増えた）は、hint が `--replace` での書き直しを案内します。
`atask report <n>` の `--format json` は `id`・`title`・`report`、`--format tsv` は番号と report の 1 行です。

[policy](roles.md) の操作名は `report` です。guarded の役割も、ガードラベルの付いた項目の report に足すことはできますが、
`--replace` はできません（終了コード 4）。

## post

作業するセッションが、まとめ役に書くためのコマンドです。`add` の短い書き方で、**今の thread** に、プリセットで決めた
ステータスと担当者の項目を作り、プリセットの名前をラベルに付けます。

```
atask post <name> <title> [-b <text>|--body-file <path|->] [--thread <name>] [--reply-to <n>]
```

| フラグ | 意味 |
|--------|------|
| `<name>` | 設定の `[post]` のプリセット。既定は `start`・`decision`（`done` で作る）、`question`・`request`・`blocker`（`waiting`）、`done`（`review`） |
| `<title>` | 題名。1 行 |
| `-b`、`--body <text>` / `--body-file <path\|->` | 説明 |
| `--thread <name>` | 今の thread の代わりに、この thread に書く |
| `--reply-to <n>` | 続きもとの項目の番号。説明の最後の行に `→ atask-<n>` を足す。その項目が無ければ終了コード 2。このフラグは `atask post -h` には出ない |

thread は次の順で決まります: `--thread` → `[thread] env` の環境変数（既定 `ATASK_THREAD`）→ cwd に当てはまる最初の
`[[thread.rules]]`。どれでも決まらなければ、`post` は終了コード 1 で失敗します。優先度とほかのラベルは付けられません（あとから `edit` で足します）。

下の例は、返事の要るプリセットの担当者を `lead` にした設定で実行しています（設定の全体は[複数のセッションで使う](workflow.md)）。

```console
$ export ATASK_THREAD=web__login
$ ATASK_ROLE=worker atask post start "ログインフォーム"
7
$ printf '%s\n' "1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）" | ATASK_ROLE=worker atask post question "初版にパスワードリセットを含めるか" --body-file -
8
$ atask show 8
atask-8 [waiting] 初版にパスワードリセットを含めるか
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:33:39+09:00
updated:  2026-11-30T19:33:39+09:00

1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）
$ ATASK_ROLE=worker atask post question "リセットは次の版で扱うか" --reply-to 8
10
$ atask show 10
atask-10 [waiting] リセットは次の版で扱うか
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:33:40+09:00
updated:  2026-11-30T19:33:40+09:00

→ atask-8
```

```console
$ ATASK_ROLE=worker atask post note x
atask: unknown post name "note"
  hint: known names: start, decision, question, request, blocker, done ([post] in config.toml)
$ atask post start x          # ~/work で、ATASK_THREAD なし
atask: cannot tell which thread to use in ~/work
  hint: pass --thread <name>, set ATASK_THREAD, or add a [[thread.rules]] entry to config.toml that matches this directory
```

## keep-open

今の thread のセッションを開けたままにしてほしい（dev サーバーを動かしている、など）と書く、または取り消します。
セッションを管理する側は、セッションを閉じる前に [keep](#keep) で読みます。

```
atask keep-open <reason> [--thread <name>]
atask keep-open --off [--thread <name>]
```

| フラグ | 意味 |
|--------|------|
| `<reason>` | 理由。1 行。空にはできない |
| `--off` | 取り消す |
| `--thread <name>` | 今の thread の代わりに、この thread（決まり方は `post` と同じ） |

印はふつうの項目です（その thread の、ラベル `keep` の `open` の項目。題名が理由）。別の理由でもう一度書くと、同じ項目の題名が変わります。
`--off` は、その thread の keep の項目を `done` にして番号を出します。印が無ければ、何も出さずに成功します。

```console
$ ATASK_ROLE=worker atask keep-open "dev サーバー（npm run dev）を動かしている"
11
$ atask keep web__login
dev サーバー（npm run dev）を動かしている
$ atask ls --thread web__login
atask-11      dev サーバー（npm run dev）を動かしている +keep
$ ATASK_ROLE=worker atask keep-open --off
11
$ ATASK_ROLE=worker atask keep-open --off
$ atask keep web__login
```

`--format json` では `{"ids": [11], "keep_open": "<理由>", "thread": "web__login"}` を出します
（何も無かった `--off` は `"ids": []` と `"keep_open": null`）。

## web

項目をこの Mac（このマシン）のブラウザで見られるようにして、ブラウザを開きます。`--lan` を付けると、同じ Wi-Fi の
スマホからも開けます。止めるのは Ctrl-C です。

```
atask web [--port <n>] [--no-open] [--interval <duration>] [--lan] [--lan-ip <address>]
```

| フラグ | 意味 |
|--------|------|
| `--port <n>` | 127.0.0.1 のポート（既定 7362。LAN のアドレスも同じポート）。`0` で空いているものを使う |
| `--no-open` | ブラウザを開かず、アドレスを出すだけにする |
| `--interval <duration>` | 画面が DB の変化を確かめる間隔（既定 `2s`、`100ms` 以上） |
| `--lan` | このマシンの LAN のアドレスでも待ち受け、スマホで開く URL（この起動の合言葉入り）と QR コードを出す。[スマホで開く（`--lan`）](#スマホで開く--lan) |
| `--lan-ip <address>` | `--lan` が選んだアドレスが違うときに、待ち受けるアドレスを指定する（`--lan` も兼ねる） |

```console
$ atask web
atask web: http://127.0.0.1:7362/ (acting as "human"; Ctrl-C stops it)
```

画面は **Now**・**Map**・**Timeline**・**Items**・**Labels** の 5 つの見方（タブはスマホでは下、広い画面では左）と、その横の 1 件です。[`[assignees]`](configuration.md#assignees) に人（`kind = "person"`）がいれば Now で、いなければ Items で開きます。アドレスの `#view=now`・`#view=map`・`#view=timeline`・`#view=items`・`#view=labels` で選べます。前のアドレスもそのまま使えます（`#view=board` は Now、`#view=list` は Items、`#assignee=user` のブックマークのように絞り込みだけのアドレスは、その絞り込みの Items で開く）。スマホでは 1 件が画面いっぱいに出て、Back で一覧の元の位置に戻ります。

- **Now**: まず見るところです。上の数を押すと、その節へ移ります。
  - **Your turn**（人が複数いれば **Waiting for people**）: 人がする・答える項目を人ごとに、自分を先頭に出します。**Answer**（open なら **Open**）で項目が開き、返事の欄に入力できる状態になります。20 件より多い人は「N more」で、その人で絞った Items が開きます。
  - **Waiting for an answer or a check**: エージェントと担当者なしの waiting・review の項目（12 件と、残りは「N more」で Items）。
  - **Agents at work**: 終わっていないもののある thread を 1 枚ずつ。thread の名前・誰の番か・その長さ・進めている項目と、これまでの報告を 1 つ 1 つの四角で出します（黄色は人の返事待ち）。押すとその thread の Timeline が開きます。8 つより多いときは「N more」で thread の一覧へ移ります。
  - **The rest**: エージェントごとの open の数、担当者なしの open の数、parked の数。押すとそれで絞った Items が開きます。
  - **Latest**: 今日起きたことの新しい 6 件（下の Days と同じ）と **Open the timeline**。
- **Map**: 仕事の全体を 1 画面の地図で見て、そこから列の板を開きます。見るだけで、カードを押すと項目が開きます（書き込みは項目の画面）。日本語と英語があります（ブラウザの言語。上のボタンで切り替えると、ブラウザが覚える）。
  - **地図**: いま動いている・終わっていない・この 7 日で終わった件数（日ごとの棒つき）、人とその番の件数、持ち手ごとのカード（決めた名前のエージェント、[`[assignees]`](configuration.md#assignees) の shape〈そのセッション全部で 1 枚〉、だれも持っていないもの、parked のもの）、ラベルの組のラベルごとのカード（組が無ければ、使われているラベルごと。多い順に 9 枚）。カードを押すとその板が、**すべての項目** で全部の板が、検索欄で見つかったもの（番号・題名・担当者・thread・ラベル）の板が開きます。
  - **板**: 状態ごとに 1 列です（スマホでは 1 列ずつ）。**着手前** は parked と、だれも持っていない open。**まとめ役の手元** は[まとめ役](configuration.md#assignees)の open。**進行中** はほかのエージェントの open。**返事・確認待ち** はエージェントと、だれも持っていない waiting・review。**人の番** は人がする・答えるもの。**終わった** はこの 7 日で done になったもの（[`post`](#post) が done・waiting で作る報告は除く）。1 列に 40 件まで出し、続きはボタンで出します。
  - **カード** には、いつからその状態か（最後に変わった日時から）と、報告ならその種類が出ます。進行中のカードには、thread の最後の報告と、**動いている**（thread に 1 時間以内の動きがあり、ブロックされておらず、返事を待つ報告が無い）か、だれの返事を待っているか、どれだけ動きが無いかが出ます。[子](items.md#親子とブロック)を持つ項目には「4 件のうち 1 件完了」、終わっていないものにブロックされている項目には「atask-3 を待つ」の印が付きます。期日（過ぎたら赤）とリンクの名前も出ます。
  - `#view=map&all=1`・`#view=map&label=web`・`#view=map&q=login` で板を開けます。
- **Timeline**: 起きたことを 2 つの見方で読みます。
  - **Threads**: 終わっていないものがあるか今日更新された thread を、Now と同じカードで出します。上の欄で名前で絞り込めます。thread を開くと、上から下への 1 本の線で出します。項目ごとに作った時刻（種類・ステータス・担当者・題名・説明の頭）、コメントごと（書いた人。`atask done -m` のメモは「closed with」）、メモなしで閉じた項目、日の変わり目、そのあいだの 10 分以上の間です。項目が返事か確認を待っていた間は **waiting for 〈名前〉**（人なら黄色）と出します。名前はその項目の今の担当者です（atask は担当者を変えた時刻を記録しないため）。最後の行はその thread の今の状態です。題名を押すと項目が開きます。項目の画面の thread のリンクも、ここでその thread を開きます（`#view=timeline&tl=threads&thread=web__login`）。
  - **Days**: 日ごとの出来事（新しい項目・コメント・閉じたもの）を新しい順に、その日の数と出します。チップで報告の種類（その日にある [`post`](#post) の名前）か **Items**（報告でない項目）だけにできます。**Earlier** で、その前の動きがあった日を下に足します。`#view=timeline&tl=days&day=2026-12-21` でその日から出します。
- **Items**: 題名と説明の文字列で絞り込み、**Filters** の中でステータス（既定は終わっていないもの。`closed` と `all` で閉じたものも。config.toml の parked のステータスと、config.toml から外したが項目に残っているステータスも選べる）・担当者・ラベル・thread でも絞り込めます。**Include put aside** で parked のものも足します。絞り込みは押すと外れるチップで出て、その下に同じ一覧を出す `atask ls` のコマンドが出ます。束ね方はステータス・担当者・`[labels]` のラベルの組で選べ、たためる節か横に並ぶ列（広い画面の既定）で出します。束の中は番の順（waiting・review・open・parked）、次に優先度、新しい順です。束ごとに 50 件と「Show N more」を出します。取るのは 2,000 件までで、それより多いときは絞り込みます。下の **Finished, updated today** は、今日閉じて更新されたものを出します（報告は **Show reports** のときだけ）。見方・絞り込み・開いている項目はアドレス（`#view=items&status=all&item=12`）に入るので、読み直しやブックマークでも残ります。**Help** に見方・ステータス・`[labels]` のラベルをまとまりごとに〈付ける人つき〉・atask の使うラベル・拒否するラベルの説明があります。
- **Labels**: 終わっていない項目を、ラベルとステータスで数えた 1 枚の表です。行は [`[labels]`](configuration.md#labels) のラベルの組 1 つのラベルです（組が複数あれば、表の上の切り替えで選ぶ。組が無い設定では、使われているラベルのうち、atask 自身が使うもの〈[`post`](#post) の名前・guard のラベル・`keep`〉と拒否されるものを除いたもの）。列は waiting・review・open・config.toml の parked のステータスと、**closed today**（今日 done・cancelled になったもの）です。数字を押すとその項目が Items で開きます（例: `#view=items&label=web&status=waiting`）。「·」は 0 です。ラベルの横の黄色い数は、その項目のうち人の番のものの数です。組のラベルを 2 つ持つ項目は両方の行で数え、いちばん下の行（**all**）では 1 回だけ数えます。その上の行は、組のラベルを持たない項目です。終わっていない項目がない（今日閉じたものだけの）ラベルは **N labels with nothing unfinished** にたたみます。人の番が多い行、次に終わっていない項目が多い行が上です。狭い画面では表だけが横にスクロールし、ラベルは見えたままです。`#view=labels&group=repo` で組を指定して開けます。
- **1 件**: 誰の番かとその長さ・ラベル・thread（その thread の Timeline へのリンク）・期日（過ぎたら赤）・リンク・説明・[report](#report)（リンクは新しいタブで開く。**Copy** で report の全文をクリップボードへ。`--lan` の平文の http ではブラウザがクリップボードを使わせないので、文を選択した状態にして、OS のメニューで写せるようにする）・コメント。その下に返事の欄があり、**Comment**（`atask comment`。⌘/Ctrl + Enter でも送れる）と **Done**（書いた文をメモにした `atask done -m`。waiting の項目では **Answer and close**）で送ります。書きかけの文は、ほかの項目を見ている間や DB の変化による自動更新では項目ごとに残ります。ブラウザのタブを再読み込みすると消えます。**More** にほかの書き込みがあります。**ステータス**（`atask edit -s`）、**優先度**（`atask edit -p`。0 で外す）、**ラベル**（付ける・外す。`atask edit -l` と `--unlabel`。打つと付けてよいラベルが候補に出る）、**report に足す**（`atask report <n> <text>`。拒否されたら理由が出て、書いた文は残る）。ほかの書き込み（追加・題名や説明の編集・report の置き換え・担当者・期日・リンク・cancel）はコマンドで行います。
- DB が変わると（ほかのセッションが書いた、など）画面が自分で読み直します。

書き込みはコマンドと同じ処理を、atask web を起動したときの役割（画面の上の `acting as`）で通します。
[policy](roles.md) とガードラベルは同じように効き、日次のバックアップも作られ、拒否されたときは同じメッセージと hint
が画面に出ます。

期日とリンクは、画面が読む JSON（`GET /api/items`・`/api/items/<n>`・`/api/board`・`/api/map`）に入っていて、項目の画面と Map のカードに出ます。
`GET /api/items` は `due_by=<yyyy-MM-dd>` と `sort=due` を受けます（`atask ls --due-by`・`--sort due` と同じ）。書き込みは
次の 2 つで、ほかの書き込みと同じ守り（下）が付きます。

| `POST` | 本文 | 同じことをするコマンド |
|--------|------|------------------------|
| `/api/items/<n>/due` | `{"due": "2027-01-15"}`（`""` で外す） | `atask edit --due` |
| `/api/items/<n>/links` | `{"add": [{"url": "https://…", "name": "PR 19"}], "remove": ["https://…"]}`（片方だけでもよい。`name` も省ける） | `atask edit --link`・`--unlink` |

待ち受けるのは 127.0.0.1 だけで（`--lan` のときを除く。下）、ほかのマシンからはつながりません。同じブラウザの
ほかのサイトへの守り:

- すべてのリクエストの `Host` ヘッダが、このサーバー（`127.0.0.1:<port>` か `localhost:<port>`）でなければ
  エラーにします（自分の名前を 127.0.0.1 に向けるサイト、DNS rebinding への守り）
- 書き込みは、JSON の本文の `POST` で、この起動のトークン（画面に埋め込んだ乱数。`X-Atask-Token` ヘッダで送る。
  起動のたびに変わる）を持ち、Go の cross-origin の確認（`Sec-Fetch-Site` / `Origin`）を通ったものだけを受けます。
  CORS のヘッダは出さないので、ほかのサイトは答えを読めず、トークンも送れません
- 画面には厳しい Content-Security-Policy（自分のスクリプトだけ・Trusted Types・frame に入れない）を付け、DB の
  文字はテキストとしてだけ画面に入れます

ポートが使われているとき（たいていは atask web がもう動いている）は、そう出して終了コード 1 で終わります。

### スマホで開く（`--lan`）

```console
$ atask web --lan
atask web: http://127.0.0.1:7362/ (acting as "human"; Ctrl-C stops it)
atask web: on the network: http://192.168.1.23:7362/?t=AbCdEfGhIjKlMnOpQrStUv (open it on a phone on the same Wi-Fi, or scan the code)
  （その URL の QR コード）
atask: warning: anyone on the same Wi-Fi who knows this URL can read and change the items (as this role)
```

2 行目の URL をスマホで開きます（QR コードをカメラで読んでもよい）。画面は同じもので、書き込みも同じようにでき、
狭い幅に合わせて並びます（一覧はカード、1 件を開くと一覧を隠して **← Back** で戻る）。

- `--lan` を付けなければ何も変わらず、127.0.0.1 だけで待ち受けます。
- 付けると、待ち受けをもう 1 つ増やします。動いていて、loopback でも point-to-point（たいていの VPN）でもない
  interface の IPv4 アドレスから、169.254.x.x を除き、私的アドレス（192.168.x.x・10.x.x.x・172.16〜31.x.x）を
  先に選びます。0.0.0.0 では待ち受けません。複数あるときはどれを選んだかを出すので、違えば `--lan-ip` で指定します。
  見つからない（ネットワークにつながっていない）ときは終了コード 1 です。
- `t=` はこの起動の合言葉です（128 bit の乱数。atask web を起動するたびに変わる）。LAN のアドレスへのリクエストで、
  合言葉が無い・違うもの、`Host` がそのアドレスでないものには、中身の無い 404 を返します。最初のページが合言葉を
  Cookie（`HttpOnly`・`SameSite=Strict`・ブラウザを閉じると消える）に入れ、アドレス欄から `t=` を消します。以後の
  画面とリクエストは Cookie で通ります。ブラウザを閉じたあとは、`t=` の付いた URL をもう一度開きます。
- 合言葉を通ったあとは同じサーバーです。書き込みには画面の書き込み用トークンが要り、cross-origin の確認を通る
  必要があります（平文の HTTP ではスマホが `Sec-Fetch-Site` を送らないので、`Origin` と `Host` の一致で確かめる）。
  CORS のヘッダは出さず、Content-Security-Policy も同じです。
- 平文の HTTP なので、URL と項目はネットワークから見えます。家の Wi-Fi など信用できるネットワークで使い、
  終わったら atask web を止めます。

## init

workspace を作ります。`.atask/` に DB（`atask.db`）と、全部の行がコメントの `config.toml`（既定のまま動く）を置き、そのディレクトリを出します。

```
atask init [dir]
```

`dir` の既定は今のディレクトリです。もう一度実行しても何も変わりません（すでにある `config.toml` と DB は残ります）。

```console
$ atask init
/home/you/work/.atask
$ ls -a .atask
.
..
atask.db
config.toml
```

`init` は必須ではありません。書き込むコマンドは、指している先に DB が無ければ作ります（[置き場](configuration.md#置き場)）。
`init` をしておくと、その下のディレクトリから workspace が自動で見つかります。

## config show

どの workspace を使っているか、どう見つけたか、動かしている役割、今の thread、有効な設定（ファイルを既定に重ねたもの。TOML）を出します。
DB は読まないので、`init` の前でも、schema version 1〜4 の DB でも動きます。

```
atask config show
```

```console
$ atask config show
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      human
thread:    (none)

[identity]
role_env = "ATASK_ROLE"
default_role = "human"

[thread]
env = "ATASK_THREAD"

[post]
start = { status = "done" }
decision = { status = "done" }
question = { status = "waiting" }
request = { status = "waiting" }
blocker = { status = "waiting" }
done = { status = "review" }

[status.open]
desc = "To do: the assignee moves it forward."

[status.waiting]
desc = "Waiting for an answer: the assignee is the one to answer."

[status.review]
desc = "Finished work waiting for a check."

[status.done]
desc = "Finished."

[status.cancelled]
desc = "Closed without being done (the reason is a comment)."
```

`found by` は `flag`（`--db`）・`env`（`ATASK_DB`）・`search`（cwd か親の `.atask/`）・`xdg` のどれかです。設定ファイルが無いときは、
`config:` の行の末尾に `(not found; using defaults)` が付きます。`--format tsv` は `キー<TAB>値` の行
（`workspace`・`database`・`config_file`・`config_exists`・`found_by`・`role`・`thread`。パスは省略なし）、`--format json` はそれに設定の全体（`config`）が加わります。

## backup

DB を `<workspace>/backups/atask-<yyyyMMdd-HHmmss>.db` にコピーして、そのファイルを出します（`--format json` では `{"file": "…"}`）。
こうして取ったコピーは、消されることも上書きされることもありません。同じ秒に 2 回取ると、2 つめの名前に `-2` が付きます。

```
atask backup
```

```console
$ atask backup
/home/you/work/.atask/backups/atask-20261130-193339.db
```

このほかに、その日の最初の書き込みの前に、atask が自分で DB をコピーします（`backups/atask-<yyyyMMdd>.db`。新しい 14 個を残す）。
[設定](configuration.md#バックアップ)を見てください。

## statuses

ステータスの一覧を出します。設定のステータス（組み込みの 5 つ、続けて config.toml の `[status]` で足したもの）を、種類・説明・
そのステータスの項目の数と一緒に出し、そのあとに、項目にあって設定に無いステータスを出します（種類 `not in config`、説明なし）。
読むだけです。

```
atask statuses
```

```console
$ atask statuses
STATUS     KIND           ITEMS  DESCRIPTION
open       built-in           2  To do: the assignee moves it forward.
waiting    built-in           0  Waiting for an answer: the assignee is the one to answer.
review     built-in           0  Finished work waiting for a check.
done       built-in           0  Finished.
cancelled  built-in           0  Closed without being done (the reason is a comment).
backlog    parked             1  Not now; moved back with atask edit <n> -s open
blocked    not in config      1
```

`--format tsv` は見出しなしの `名前<TAB>種類<TAB>数<TAB>説明` の行、`--format json` は `{"name", "kind", "desc", "items"}` の配列です。
種類の意味は[項目](items.md#ステータス)。

## labels

ラベルの一覧を出し、`[labels]` のまとまりに名前を登録し、項目のラベルを整理します。付けてよいラベルは[項目](items.md#付けてよいラベルと説明)、
設定は[設定](configuration.md#labels)に書きました。

```
atask labels
atask labels add <まとまり> <名前> -d '<説明>'
atask labels rm <名前>
atask labels merge <前> <後> [--apply]
atask labels --prune [--apply]
```

| フラグ | 意味 |
|--------|------|
| `-d`、`--desc` | `add`: 何のためのラベルか（1 行。必須） |
| `--apply` | `merge` と `--prune`: 項目を変える（なしでは、変わる内容を出すだけ） |
| `--prune` | 設定で許されていないラベルと、それを外す項目の数 |

**`atask labels`** は、設定のラベル（`[labels.names]`・登録した名前・`[post]` の名前・守るラベル・`keep`・`[labels.deny]`）と、
項目に付いているラベルを全部出します。1 件も使われていないものも出します。列は、種類・説明と付ける人・終わっていない項目〈done・cancelled 以外。parked も数える〉の数・全部の数・
最後に項目が変わった日です。並びは下の種類の順、その中は件数の多い順です。どの役割でも使えます。この節の出力は、テストの記録 `internal/cli/testdata/labels.golden` から（一部の行を省いた）です。

| 種類 | 意味 |
|------|------|
| `names` | `[labels.names]` に書いたもの |
| `group:<まとまり>` | そのまとまりに `atask labels add` で登録したもの |
| `post`・`guard`・`keep` | atask が意味を持たせるラベル。いつでも付けられる |
| `any` | config.toml に `[labels]` が無い: どのラベルも付けられる |
| `deny` | `[labels.deny]` にある: 拒否する（説明の列に hint を出す） |
| `not allowed` | `[labels]` に無い（または、設定から消えたまとまりに登録されている）: 拒否する |

```console
$ atask labels
LABEL         KIND           OPEN    ALL  LAST        DESCRIPTION
kaizen        names             1      1  2026-01-02  a note on how the work is done (by manager)
seen          names             0      0  -           a decision the manager has read (by manager)
atask         group:repo        2      2  2026-01-02  atask (kmk2t/atask) (by manager, designer)
label-status  group:series      0      0  -           labels and statuses (docs/label-status.md) (by designer)
question      post              1      1  2026-01-02  an item made by atask post question
feature       guard             1      1  2026-01-02  a request from the user (by manager)
keep          keep              1      1  2026-01-02  atask keep-open: the thread's session should stay open
backlog       deny              0      1  2026-01-02  refused: backlog is a status: atask edit <n> -s backlog
heritage      not allowed       0      2  2026-01-02  not in [labels]
```

`--format tsv` は見出しなしの `name<TAB>kind<TAB>open<TAB>all<TAB>last_used<TAB>desc<TAB>by<TAB>hint` の行（`kind` は `group:<まとまり>` の形）、
`--format json` は `{"name", "kind", "group", "desc", "by", "hint", "open", "all", "last_used"}` の配列です。

**`atask labels add <まとまり> <名前> -d '<説明>'`** は、`[[labels.groups]]` のまとまりに名前を説明つきで登録します。できるのは、そのまとまりの
`register` に入った役割だけです（ほかは終了コード 4。hint は役割の `ask`、無ければ登録できる役割）。`-d` は必須です。名前が
`[labels.names]`・`[labels.deny]`・atask の使うラベル・ほかのまとまりの登録と重なれば終了コード 1 です。同じまとまりにもう一度打つと、説明を上書きします。

```console
$ atask labels add series label-status -d 'labels and statuses (docs/label-status.md)'
label label-status registered in the group series: labels and statuses (docs/label-status.md)
```

**`atask labels rm <名前>`** は登録を取り消します（同じ役割）。そのラベルの付いた項目があれば終了コード 3 で、hint がその項目の探し方
（`atask ls -l <名前> --all`）と、外し方・まとめ方を出します。

**`atask labels merge <前> <後>`** は、`<前>` の付いた項目に `<後>` を付けて `<前>` を外します（表記ゆれ・同義を 1 つにする）。`<後>` は
付けてよいラベルであること（ほかは終了コード 1）。`--apply` なしでは `<前>` の付いた項目の数を出すだけです。付けると、
1 つの transaction で項目を変え、`updated_at` は変えません（ラベルの整理で一覧の並びを動かさない）。先に DB のコピーは作りません。要るときは [backup](#backup) で取ります。

```console
$ atask labels merge game atask
merge game into atask: 1 item(s) have game (0 of them have atask too); updated_at is kept
nothing was written; to merge: atask labels merge game atask --apply
$ atask labels merge game atask --apply
merged game into atask on 1 item(s) (0 of them had atask already); updated_at is kept
```

**`atask labels --prune`** は、項目に付いているラベルのうち設定で許されていないもの（種類 `deny` と `not allowed`）と、それを外す項目の数を
出します。`--apply` を付けると、1 つの transaction で全部の項目から外します（`merge` と同じく、先にコピーは作りません）。`updated_at` は変えません。
`[labels]` が無ければ外すものはありません。

```console
$ atask labels --prune
labels to take off (not allowed by config.toml):
LABEL     KIND          OPEN    ALL  LAST        WHY
backlog   deny             0      1  2026-01-02  refused: backlog is a status: atask edit <n> -s backlog
ready     deny             1      1  2026-01-02  refused: ready is gone: leave it open
heritage  not allowed      0      2  2026-01-02  not in [labels]
would take 4 label(s) off 3 item(s); updated_at is kept
nothing was written; to take them off: atask labels --prune --apply
```

`--format json` は `{"applied", "items", "labels"}`（`labels` は一覧の行に `removed`〈そのラベルを外す項目の数〉を足したもの）、
`merge` は `{"applied", "from", "to", "items", "added"}` です。

`merge --apply` と `--prune --apply` はたくさんの項目を変えるので `edit` が要り、`deny` に `edit` がある役割と `guarded` の役割
（守るラベルの付いた項目に触れない）は拒否します（終了コード 4）。一覧と `--apply` なしの実行は、どの役割でもできます。

## assignees

[`[assignees]`](configuration.md#assignees) の担当者の名前を、項目の数つきで出します。1 つの名前（または同じ接頭辞の名前
すべて）の項目に、別の名前を付け直すこともします。

```
atask assignees
atask assignees rename <from> <to> [--apply]
```

| フラグ | 意味 |
|--------|------|
| `--apply` | `rename`: 項目を変える（なしのときは、変わるものを出すだけ） |

**`atask assignees`** は、決めた名前、次に形（shape）を、それぞれの種類（`person` か `agent`）、終わっていない項目の数
（done・cancelled 以外。parked も数える）、何のための名前かといっしょに出します。形は、担当者がその形に当てはまる項目を数えます。
そのあとに、担当者のいない終わっていない項目、`[assignees]` が許さないのに使われている名前（終わった項目もあるときは全部の項目の数つき）、
`how_to_add` が続きます。`[assignees]` がないときは、使われている名前を出し、どの名前でも使えると書きます。どの役割でも実行できます。
この節の出力は、テストの記録 `internal/cli/testdata/assignees.golden` のものです。

```console
$ atask assignees
NAME                    KIND    ITEMS  DESC
user                    person      0  The human: does it (open) or answers it (waiting, review)
manager                 agent       0  The coordinator
worker:{repo}/{task}    agent       0  A worker session that has the item in hand
(nobody)                            1
Not allowed by [assignees] (in use):
  session:atask/x                   1  (2 in all)
  session:web/login                 1
To give their items an allowed name: atask assignees rename <from> <to>
To add a name: ask the manager to add it to [assignees] in config.toml
```

`--format tsv` は `what<TAB>name<TAB>kind<TAB>items<TAB>all<TAB>desc` の行を、見出しなしで出します（`what` は
`name`・`shape`・`nobody`・`not-allowed`）。`--format json` は
`{"listed", "how_to_add", "names", "shapes", "nobody", "not_allowed"}` です（行ごとに `items` と `all`）。

**`atask assignees rename <from> <to>`** は、担当者が `<from>` の項目すべて（終わったものも）の担当者を `<to>` にします。
両方の最後に `*` を付けると接頭辞で名前を変えます。`atask assignees rename 'session:*' 'worker:*'` は
`session:atask/x` を `worker:atask/x` にします。特別なのは最後の `*` だけです。`--apply` なしでは、変わるものを出すだけです。
`--apply` を付けると、1 つの transaction で項目を変え、`updated_at` は変えず、コメントも書きません。先に DB のコピーは
作らないので、ほしいときは [backup](#backup) で取ります。

```console
$ atask assignees rename 'session:*' 'worker:*'
would rename (finished items too; updated_at is kept):
  session:atask/x → worker:atask/x      1 (0 unfinished)
  session:web/login → worker:web/login  1 (1 unfinished)
  total                                 2 (1 unfinished)
nothing was written; to rename: atask assignees rename 'session:*' 'worker:*' --apply
```

使い方の誤り（終了コード 1、何も書かない）になるのは、片方だけが `*` で終わるとき、2 つが同じとき、`<to>` が空のとき
（1 件の担当者を空にするには `atask edit <n> -a ""`）、新しい名前を `[assignees]` が許さないとき（エラーに許す名前を出す）です。
当てはまる項目がないときは、そう出して終了コード 0 で終わります。`--format json` は
`{"applied", "from", "to", "names", "items", "open"}`（`names` は、変わる担当者ごとの `{"from", "to", "items", "open"}`）、
`--format tsv` は担当者ごとに `from<TAB>to<TAB>items<TAB>open<TAB>applied` の 1 行です。

`rename --apply` に要るものは `labels merge --apply` と同じです。`deny` に `edit` がある役割と `guarded` の役割には
拒否します（終了コード 4）。

## migrate

古い形の DB を今の形（schema version 8）に移します。2026 年 12 月より前の atask が書いた DB（todo・inbox の entry・チケットが別々。schema version 1〜4）は
項目とコメントに、schema version 5（`[status]` より前）・6（[report](#report) より前）・7（[リンク](items.md#リンク)と[期日](items.md#期日)より前）の DB は version 8 に移します。`--apply` なしでは、
読むだけで、何が起きるかを出します。移したあとは、古い atask ではその DB を開けません。

```
atask migrate [--apply]
```

| フラグ | 意味 |
|--------|------|
| `--apply` | 1 つのトランザクションで移す。先にコピーは作らない（要るときは [backup](#backup) で取る） |

今の形の DB では、することがありません。

```console
$ atask migrate
nothing to migrate: the database is already in the current format
```

schema version 5・6・7 の DB は、項目の表を作り直して行を写します。番号・索引・コメントは変えません。version 5 からは
（テストの期待出力 `internal/cli/testdata/migrate-v5.golden` から）、5 つのステータスに限る決まりを外し（`[status]` のステータスを
書けるようにする）、登録したラベルの表を作ります。version 5・6 からは空の report の列を、どの版からも期日とリンクの空の列を足します。1 回の `--apply` で
最後まで進みます。

```console
$ atask ls
atask: the database is in an older format (schema version 5; this atask uses 8); nothing was changed
  hint: run `atask migrate` to see what would be moved, then `atask migrate --apply`
$ atask migrate
schema version 5: what moving the database to version 8 would change
  items          4  kept with their numbers: open 1, waiting 1, review 0, done 1, cancelled 1
  comments       3  kept
  - items.status: the check for the five built-in statuses is lifted, so the statuses of [status] in config.toml can be written
  - label_names: created, empty (labels registered with a description)
  - items.report: added, empty on every item (what was done, written with atask report)
  - items.due and items.links: added, empty on every item (a due date and web links, written with atask add / edit)
afterwards an atask that uses version 5 cannot open the database
nothing was written; to move the data: atask migrate --apply
$ atask migrate --apply
schema version 5: what moving the database to version 8 changed
  …
migrated: the database is now schema version 8 (an atask that uses version 5 cannot open it)
```

version 6 からは最後の 2 つの変更だけ、version 7 からは最後の 1 つだけが出ます。schema version 4 の DB では次のように出ます（テストの期待出力 `internal/cli/testdata/migrate.golden` から。schema version 1〜4 の DB は version 8 まで一度に移ります）。

```console
$ atask migrate
Old database (schema version 4): what would become items and comments
  todos          6  numbers kept
  entries        8  numbers + 1000
  tickets        5  numbers 1009–1013
  keep-open      1  number 1014
  items         20  open 5, waiting 3, review 2, done 7, cancelled 3
  comments       5  from closing notes
open entries that would get no assignee: 3 ([post] names nobody for them)
  (to say whose turn they are, write [post] with assignee = "<who>" in config.toml before --apply,
   or use atask edit <n> -a <who> afterwards)
awaiting, counts, open-count and keep answer as before for every thread
nothing was written; to move the data: atask migrate --apply
```

何がどこへ移るか:

- todo の番号はそのまま。
- inbox の entry は、番号に 1000（todo の最大の番号がそれ以上なら、その上の 1000 の倍数）を足し、kind をラベルにします。
  まだ open の entry の担当者は、移すときの設定の `[post]`（その kind のプリセット）から取ります。
- チケットは series 名のラベルが付いた項目になります（番号は entry のあと）。
- keep-open の印は、ラベル `keep` の `open` の項目になります。
- 閉じたときのメモはコメントに、なくなる列（待ち・次・場所・参照、チケットのファイル・ブロック・未達の gate）は説明の末尾の行になります。
- 移したあとに `awaiting`・`counts`・`open-count`・`keep` の答えが変わる thread を出します（セッションと同じ thread の「待ちの todo」「review のチケット」は、
  その thread の項目として数えられるようになります）。

古い形の DB は、移すまで触りません。DB を読み書きするコマンドは、`migrate` のほかは終了コード 3 で止まります（`help`・`version`・`config show` は動きます）。
戻すときは、`backups/` のコピー（日次のものか、移す前に `atask backup` で取ったもの）と古い実行ファイルを戻します。`--format tsv` と `--format json` は、同じ数を `キー<TAB>値` の行と 1 つのオブジェクトで出します。

## awaiting

セッションを管理するスクリプト向けです。thread が誰かを待っているかを答えます。その thread のいちばん新しい項目
（番号が最大のもの。keep-open の項目は除く）が `waiting` か `review` なら名前を出し、そうでなければ何も出しません。
名前は、その項目のラベルのうちプリセットの名前（`question`・`request`・`blocker`・`done` など）で、無ければステータスです。担当者は見ません。

```
atask awaiting <thread>
```

```console
$ atask awaiting web__login
question
$ atask awaiting web__login --format tsv
question	8
$ atask awaiting web__login --format json
{
  "id": 8,
  "kind": "question",
  "thread": "web__login"
}
$ atask done 8 -m "含めない"
8
$ atask awaiting web__login
$ atask awaiting no__such --format json
{
  "id": null,
  "kind": null,
  "thread": "no__such"
}
```

既定の `text` は名前だけです。番号は `--format tsv`（`名前<TAB>番号`）か `json` で出ます。ない thread は「なし」で、終了コード 0 です。

## counts

セッションを管理するスクリプト向けです。項目のある thread ごとに `thread<TAB>数` を出します。数えるのは、返事の要るプリセット
（`[post]` のうちステータスが `waiting` か `review` のもの）のラベルが付いた項目で、今のステータスは問いません。
返事をしても減らないので、数が増えたら「新しく書かれた」と分かります。そういう項目のない thread は `0` で出ます。並びは thread 名の順です。

```
atask counts
```

```console
$ atask counts
web__login	1
web__readme	0
$ atask counts --format json
[
  {
    "thread": "web__login",
    "count": 1
  },
  {
    "thread": "web__readme",
    "count": 0
  }
]
```

`text` と `tsv` は同じ形です。見るのはラベルで、どう作ったかではありません。`atask add -l question --thread …` で作った項目も数えます。

## open-count

セッションを管理するスクリプト向けです。thread の `waiting` と `review` の項目の数を出します（`open` の項目は数えません）。
その thread の項目が 1 件も無ければ `-` です。

```
atask open-count <thread>
```

```console
$ atask open-count web__login
1
$ atask open-count no__such
-
$ atask open-count web__login --format json
{
  "open": 1,
  "thread": "web__login"
}
```

json では、項目のない thread の `"open"` は `null` です。

## keep

セッションを管理するスクリプト向けです。thread の keep-open の理由を出します。無ければ何も出しません（[keep-open](#keep-open)）。

```
atask keep <thread>
```

```console
$ atask keep web__login
dev サーバー（npm run dev）を動かしている
$ atask keep web__login --format json
{
  "keep_open": "dev サーバー（npm run dev）を動かしている",
  "thread": "web__login"
}
```

json では、無いとき `"keep_open"` は `null` です。

## version

```console
$ atask version
atask 24e0a7b
```

版はビルドのときに入ります（`make build`・`make install`）。`go install …@v0.0.1` ではタグ（`atask v0.0.1`）が、
素の `go build` では `atask dev` と出ます。

## help

`atask help`（または引数なしの `atask`）は、全コマンドの書式と要約、ステータス、全体のフラグ、終了コードを出します。

```console
$ atask help
atask — a small task list for agents and humans, backed by SQLite

Everyday:
  atask add <title> [-b <text>|--body-file <path|->] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]']
      add an item; prints its number
  atask ls [-s <status,…>] [-a <who>|--who people|agents|nobody] [-l a,b] [--thread <name>|--mine] [--all|--closed] [--since <day>] [--grep <text>] [--due-by <day>] [--sort due]
      list unfinished items: by priority, then the most recently updated (one thread: by number); --who: only items assigned to a person ([assignees] kind = "person"), to anyone else, or to nobody; --due-by: only items due on or before the day (or today)
  atask board [-l a,b] [--all]
      the unfinished items by whose turn they are: waiting for people (a person's items), waiting for an answer or a check (waiting or review with an agent or nobody), in progress (open with an agent); open items nobody has and parked ones are counted (--all lists the open items nobody has)
  atask show <n>
      show one item with its description and comments
  atask edit <n> [--title …] [-b …|--body-file …] [-s <status>] [-a <who>] [-p <n>] [-l a,b] [--unlabel a,b] [--thread <name>] [--due <day>] [--link '<url> [<name>]'] [--unlink <url>]
      change one item (-l adds labels, -a "" clears the assignee, -p 0 removes the priority, --due "" the due date; --link adds a link, --unlink removes one)
  atask done <n>... [-m <note>]
      finish items; the note is kept as a comment on each (already done: nothing is written; cancelled: becomes done); of several, one that fails does not stop the others
  atask cancel <n>... -m <reason>
      close items as not done (already cancelled: nothing is written; done: becomes cancelled); of several, one that fails does not stop the others
  atask reopen <n>
      make a done or cancelled item open again
  atask comment <n> <text>|--body-file <path|->
      add a comment to an item
  atask report <n> [<text>|--body-file <path|->] [--replace]
      show an item's report (what was done, in words that can go outside), add text to its end, or --replace it

Talking between sessions:
  atask post <name> <title> [-b <text>|--body-file <path|->] [--thread <name>] [--reply-to <n>]
      add an item to the current thread from a [post] preset (start, question, done …); prints its number
  atask keep-open <reason>|--off [--thread <name>]
      say (or take back) that the thread's session should stay open

Other:
  atask web [--port <n>] [--no-open] [--interval <duration>] [--lan] [--lan-ip <address>]
      serve the items to a browser on this machine (127.0.0.1), with done, comment, status, priority and labels (--lan: for phones on the same network too)
  atask init [dir]
      create .atask/ (database and config.toml) in dir (default: cwd)
  atask config show
      show the workspace in use and the effective config
  atask statuses
      list the statuses: kind (built-in, parked, not in config), description and number of items
  atask labels [add <group> <name> -d <desc> | rm <name> | merge <from> <to> [--apply] | --prune [--apply]]
      list the labels with what they are for, who puts them on and how many items have them; add / rm register a name in a group of [labels]; merge moves items to another label; --prune takes off the labels config.toml does not allow (merge and --prune write only with --apply)
  atask assignees [rename <from> <to> [--apply]]
      list the assignee names and shapes in [assignees] with their kind (person or agent), what each is for and how many unfinished items each has, then the names in use that [assignees] does not allow; rename gives every item assigned to <from> the assignee <to> (a trailing * on both renames by prefix: 'session:*' 'worker:*'; writes only with --apply; updated_at is kept)
  atask backup
      copy the database to <workspace>/backups/ (VACUUM INTO); prints the file
  atask migrate [--apply]
      show what moving an older database (schema version 1 to 7) to the current format would do; --apply moves it
  atask awaiting <thread>
      for scripts: the name of the thread's newest item when it is waiting or in review (else nothing); --format tsv adds the number (name<TAB>number)
  atask counts
      for scripts: thread<TAB>number of items posted as waiting or review, for every thread
  atask open-count <thread>
      for scripts: the number of waiting and review items (- if the thread has no items)
  atask keep <thread>
      for scripts: the thread's keep-open reason (else nothing)
  atask version
      print the version
  atask help
      show this help

Statuses: open (to do), waiting (for an answer), review (for a check), done, cancelled;
  [status] in config.toml adds parked ones (put aside, not in the default list): atask statuses
Labels: [labels] in config.toml can list the labels that may be used, with what each is for: atask labels
Assignees: the assignee is whoever has the turn now; [assignees] in config.toml can list the names that may be
  used, each a person or an agent: atask assignees
Item numbers: <n> is atask-12 or 12. Text for people writes atask-12 (not #12, which reads as a GitHub
  pull request); add, post, tsv and json give the bare number for scripts.

Global flags (before or after the command):
  --db <path>      database file or workspace directory (else ATASK_DB, .atask/ upwards, $XDG_DATA_HOME/atask)
  --format <fmt>   text (default), tsv or json

Exit codes: 0 ok, 1 usage, 2 not found, 3 wrong state, 4 refused by policy
```

`atask -h`・`atask --help` は `atask help` と同じものを出します。`atask <コマンド> -h`（`--help` でも）は、書式の行、要約、
フラグごとの 1 行を出します（短い名前と長い名前は同じ行。`--db` と `--format` は `atask help` が説明するので省きます）。

```console
$ atask done -h
Usage: atask done <n>... [-m <note>]
  finish items; the note is kept as a comment on each (already done: nothing is written; cancelled: becomes done); of several, one that fails does not stop the others
Flags:
  -m, --note         note, kept as a comment
```

## 古いコマンド名

| 打ったもの | 起きること |
|------------|------------|
| `atask resolve <n> [--note <text>] [--if open]`、`atask close <n> …` | 次の 1 版だけ `atask done` として動く（`atask help` には出ない）。`--note` は `-m`。`--if open` を付けると、すでに `done` / `cancelled` の項目では終了コード 3 で失敗する。`--if` に書けるのは `open` だけ |
| `atask todo …`・`threads`・`ticket …`・`export …`・`history …`・`import …` | なくなった。代わりのコマンドを案内して、終了コード 1 |

```console
$ atask resolve 1 --if open
atask: item 1 is already done
  hint: check it with: atask show 1
$ atask todo ls
atask: atask todo is gone: todos are items now
  hint: use atask ls / add / edit / done (atask todo set → atask edit)
```
