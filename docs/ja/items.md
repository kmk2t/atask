# 項目

[English](../en/items.md) · ほかのページ: [コマンド](commands.md) · [設定](configuration.md) ·
[役割と制限](roles.md) · [複数のセッションで使う](workflow.md) · [スクリプトから使う](scripting.md)

atask が扱うものは、すべて**項目**（誰かが処理して終わらせるもの）です。todo も、作業セッションからの質問も、承認の依頼も、
完了の報告も、同じ項目です。違うのは**ステータス**（今どういう番か）と**担当者**（誰の番か）だけです。

- [フィールド](#フィールド)
- [ステータス](#ステータス) · [担当者](#担当者) · [優先度](#優先度) · [ラベル](#ラベル) · [thread](#thread) · [期日](#期日) · [リンク](#リンク)
- [コメント](#コメント) · [report](#report) · [日時](#日時) · [しないこと](#しないこと)

## フィールド

| フィールド | tsv / json での名前 | 決まり | 設定するもの |
|------------|---------------------|--------|--------------|
| 番号 | `id` | 全部で 1 本の通し番号（1 から）。使い回さない | `add` / `post` / `keep-open` が振る |
| 題名 | `title` | 1 行。空にはできない | `add <title>`、`edit --title` |
| 説明 | `body` | 自由文。長さの制限なし。空でもよい | `-b`、`--body-file` |
| ステータス | `status` | `open` / `waiting` / `review` / `done` / `cancelled`、または config.toml の `[status]` で足したもの（[置いておくステータス](#置いておくステータスparked)） | `add -s`、`edit -s`、`done`、`cancel`、`reopen` |
| 担当者 | `assignee` | タブを含まない 1 行なら何でも。空でもよい | `-a`（`edit -a ""` で空に） |
| 優先度 | `priority` | `0`（なし）か 1 以上の数。小さいほど上 | `-p`（`edit -p 0` で外す） |
| ラベル | `labels` | 1 語のラベルをいくつでも。並べ替えて重複なしで持つ | `add -l`、`edit -l` / `--unlabel` |
| thread | `thread` | タブ・改行を含まない名前。空でもよい | `--thread`（`edit --thread ""` で外す）、`post` |
| 期日 | `due` | 日付 1 つ（`yyyy-MM-dd`）。空でもよい | `--due`（`edit --due ""` で外す） |
| リンク | `links` | http か https のアドレスをいくつでも。同じアドレスは 1 本だけ。短い名前を付けられる。足した順に持つ | `add --link`、`edit --link` / `--unlink` |
| 作成・更新・閉じた日時 | `created_at`・`updated_at`・`closed_at` | UTC との差つきのローカル時刻。`closed_at` は `done` / `cancelled` のあいだだけ | atask が入れる |
| report | `report` | そのまま外に出せる自由文（書く前に調べる）。空でもよい | `report` |

項目には、このほかに**コメント**が付きます（[下](#コメント)）。

## ステータス

| ステータス | 意味 | 動く人 |
|------------|------|--------|
| `open` | やること | 担当者が進める |
| `waiting` | 返事がないと進めない | 担当者が返事をする |
| `review` | 終わったと報告した | 担当者が確かめる |
| `done` | 終わった | なし |
| `cancelled` | やめた（理由つき） | なし |

`open`・`waiting`・`review` が**終わっていない**ステータスで、`atask ls` が出すのはこれです。`done`・`cancelled` が**終わった**ステータスで、
`ls` では `--all`・`--closed`・`-s` を付けたときだけ出ます。

この 5 つは**組み込み**です。意味（終わったか・返事待ちか）を atask のコードが持つので、外せません。`atask statuses` が、
ステータスごとに説明と項目の数を出します。組み込みの説明は既定では次のとおりで、config.toml の `[status.<name>] desc = "…"` で
置き換えられます（[設定](configuration.md#status)）。

| ステータス | 既定の説明 |
|------------|------------|
| `open` | To do: the assignee moves it forward. |
| `waiting` | Waiting for an answer: the assignee is the one to answer. |
| `review` | Finished work waiting for a check. |
| `done` | Finished. |
| `cancelled` | Closed without being done (the reason is a comment). |

### 置いておくステータス（parked）

config.toml で、もう 1 つの種類「置いておく（**parked**）」のステータスを足せます。`backlog`（今はやらない）や
`blocked`（ほかの項目を待つ）のような、脇に置いておく項目のためのものです。

```toml
[status.backlog]
kind = "parked"
desc = "Not now; moved back with atask edit <n> -s open"
```

parked の項目は:

- **終わっていない**: `closed_at` は空のまま。`reopen` の対象でもありません。
- **返事待ちに数えない**: `awaiting`・`open-count` と、それを読むセッションの道具は数えません。
- **ふだんの一覧に出ない**: `atask ls` と `atask web` の「unfinished」は `open`・`waiting`・`review` だけを出します。
  `atask ls -s backlog`・`ls --all`・`atask statuses`（数）で見えます。

戻すときは `atask edit <n> -s open`。権限はほかのステータスと同じで、parked から `done` には `done`、`cancelled` には `cancel`、
`done` / `cancelled` から parked には `reopen` の権限が要ります。

### config.toml から外したステータス

config.toml からステータスを外しても、その項目はそのステータスのままです（DB は何も変わりません）。

- **書くとき**（`add -s`・`edit -s`・`atask web` のステータス）は、設定にあるステータスだけを受けます。ほかは終了コード 1 で拒否し、
  hint に使えるものの一覧を出します（`statuses: open, waiting, …, backlog (see: atask statuses)`）。
- **読むとき**（`ls -s`・`atask web` の絞り込み）は、1 語の名前ならどれでも受けます（その項目を探せるように）。設定に無い名前は
  stderr に注意を 1 行出します（打ち間違いに気づくため。終了コードは 0）: `atask: warning: status "blocked" is not in config.toml (see: atask statuses)`
- `atask statuses` は、そのステータスを `not in config` として項目の数と一緒に出します。
- その項目のほかの欄（担当者・ラベル・コメントなど）は変えられます。設定にあるステータスに変えれば（`atask edit <n> -s open`）、
  ふつうの項目に戻ります。

### ステータスの変え方

決まった道筋はありません。どのステータスからどのステータスへも変えられます。はじめから好きなステータスで作ることもできます
（`atask add … -s waiting`。`post` は、プリセットに応じて `done`・`waiting`・`review` の項目を作ります）。

| コマンド | 変える前 | 変えた後 | 補足 |
|----------|----------|----------|------|
| `atask edit <n> -s <status>` | どれでも | どれでも | コメントは残さない。`done` にするには `done`、`cancelled` にするには `cancel`、`done` / `cancelled` からほかへ変えるには `reopen` の許可も要る（[役割と制限](roles.md)） |
| `atask done <n> [-m <note>]` | `open`・`waiting`・`review`・`cancelled` | `done` | メモはコメントになる。すでに `done` なら何も書かない（メモも） |
| `atask cancel <n> -m <reason>` | `open`・`waiting`・`review`・`done` | `cancelled` | 理由は必須で、コメントになる。すでに `cancelled` なら何も書かない |
| `atask reopen <n>` | `done`・`cancelled` | `open` | 終わっていない項目には何も書かない |
| `atask keep-open --off` | `open`（その thread の `keep` の項目） | `done` | |

変えるものが無かったコマンドも成功し（終了コード 0）、番号を出します。ステータスが `done` / `cancelled` になるときに閉じた日時が入り、
そこから出るときに消えます。

よくある動き:

```
open ──(edit -s waiting)──► waiting ──(done -m "<返事>")──────► done
open ──(edit -s review)───► review  ──(done -m "<確かめた>")──► done
open / waiting / review ──(cancel -m "<理由>")──► cancelled
done / cancelled ──(reopen)──► open
```

### ステータスと担当者を合わせて読む

```sh
atask ls -s waiting,review     # 誰かの番で止まっているもの全部
atask ls -a alice              # alice の番のもの全部
atask ls -s open               # やること
atask ls -s review -l feature  # 確かめる報告（ある種類のものだけ）
```

## 担当者

担当者は、いま番が回っている人です。open の項目を進める人、waiting の項目に返事をする人、review の項目を確かめる人です。
ただ置いてある項目（まだ誰も動かなくてよいもの）に担当者はいません。担当者は名前です。人の名前、役割（`lead`）、セッションの名前などで、
動かしている**役割**とは関係ありません（役割はコマンドに何ができるかを決め、担当者は誰の番かを表すだけです）。

- [`[assignees]`](configuration.md#assignees) がなければ、どの名前も使えます。書くと、`add -a` と `edit -a` は書いていない名前を
  拒否し（終了コード 1）、名前はそれぞれ**人**（person）か**エージェント**（agent）です。
- `atask ls -a <who>` は全体が完全に一致するものを出します。`atask ls -a ""` は担当者のない項目です。
  `atask ls --who people|agents|nobody` は種類で絞り込みます。
- `atask edit <n> -a <who>` で項目を回します。`-a ""` で空にします。
- `post` は、プリセットから担当者を入れます（`[post] question = { status = "waiting", assignee = "lead" }`）。
- `atask assignees` は名前を項目の数つきで出し、`atask assignees rename` は 1 つの名前をすべての項目で付け直します。

### 誰の番か: board

[`atask board`](commands.md#board)（と `atask web` の Now）は、終わっていない項目すべてを、ステータスと担当者の種類で 1 か所に
まとめます。

| | open | waiting, review |
|---|---|---|
| 人が担当者 | Waiting for people（やること） | Waiting for people（返事・確かめる） |
| エージェントが担当者 | In progress | Waiting for an answer or a check |
| 担当者なし | Not assigned（数だけ） | Waiting for an answer or a check |

parked の項目は別に数えます（「Put aside」）。

## 優先度

1 以上の数で、小さいほど上です。付けなくてもかまいません。`0` は「なし」で、tsv と json では、優先度のない項目は `0` と出ます。
`atask ls` は、優先度のあるもの（1, 2, 3 …）を先に、ないものを後に並べ、それぞれの中は更新の新しい順です。`-p 0` で外します。負の数は断ります。

## ラベル

ラベルは 1 語です。1 つの項目にいくつでも付けられます。

- 40 文字まで。空白とコンマは使えません。`-` `+` `@` では始められません（一覧が `+ラベル` `@担当` と書くため）。
- `-l a,b` と `-l a -l b` は同じです。`add -l` は付ける、`edit -l` は**足す**、`edit --unlabel` は外す。
- `atask ls -l a,b` は、書いたラベルを全部持つ項目を出します。

ラベルは自由に決められますが、次の 3 種類は atask にとって意味があります。

| ラベル | 意味 |
|--------|------|
| `[post]` のプリセットの名前（既定は `start`・`decision`・`question`・`request`・`blocker`・`done`） | `atask post <name>` が付ける。`awaiting` は thread が待っている理由としてこの名前を出し、`counts` は返事の要るプリセットのラベルが付いた項目を数える |
| `keep` | thread の keep-open の印（`atask keep-open`）。`awaiting` はこの項目を飛ばす。ほかの用途には使わない。プリセットの名前にもできない |
| 守るラベル（`[policy] guard_labels`） | `guarded` の役割から項目を守る。[役割と制限](roles.md#守るラベル) |

atask の知らない使い方としてよくあるのは、作業する repo のラベル（`-l web`）を付け、1 つの設計のチケットは説明に依頼の項目（`part of: atask-18`）を書き、先のチケットを待つものをステータス `blocked` にする形です。
open のものが着手してよいものです（[複数のセッションで使う](workflow.md#チケット)）。

### 付けてよいラベルと説明

ラベルを自由に付けていると、しばらくして `bug`・`later` や古い series 名が何のためだったか分からなくなります。config.toml の
`[labels]`（[設定](configuration.md#labels)）に、使ってよいラベルを、何のための印か（`desc`）と誰が付けるか（`by`）つきで書けます。
書かなければ、どのラベルも付けられます。

`[labels]` があるとき、項目に付けられるのは次のラベルです。

- `[labels.names]` に書いたもの
- `[[labels.groups]]` のまとまり（repo・チケットの series など）に、そのまとまりの `register` の役割が
  `atask labels add <まとまり> <名前> -d '<説明>'` で**登録した**もの
- atask が意味を持たせるラベル（上の表）

調べるのは付けるラベルだけです（`add -l`・`edit -l`・`atask web` のラベルの追加）。拒否は終了コード 1 で、hint が付きます。

```console
$ atask add "docs を直す" -l kaizn
atask: label "kaizn" is not in [labels] (config.toml)
  hint: did you mean kaizen?
        to register it: atask labels add repo kaizn -d '<what it is for>'
        ask the lead to add it to [labels] in config.toml
$ atask edit 12 -l backlog
atask: label "backlog" is not allowed (labels.deny)
  hint: backlog is a status: atask edit <n> -s backlog
```

hint には、近い名前（編集距離 2 以内か、3 文字以上で片方がもう片方を含むもの。3 つまで）、自分の役割で登録できるときは登録のコマンド、設定の
`how_to_add` の文が出ます。

すでに付いているラベルは調べません。`[labels]` で許されなくなったラベルの付いた項目も、ほかの欄はふだんどおり変えられ、
`atask ls -l <ラベル>` で見つかり、`atask edit <n> --unlabel <ラベル>` で外せます。

`atask labels` は、ラベルごとに判定・説明・付ける人・終わっていない項目と全部の項目の数・最後に項目が変わった日を出します。整理にも使います:
`atask labels merge <前> <後>` は同じ意図のラベル（表記ゆれ・同義）を 1 つにまとめ、`atask labels --prune` は設定で許されていないラベルを
外します。どちらも `--apply` を付けるまで何も変えず、付けると先に DB を `backups/` に写し、`updated_at` は変えません
（[コマンド](commands.md#labels)）。

## 親子とブロック

項目に、親や待っている相手の欄はありません。説明の中の 2 種類の行に書き、[`atask web`](commands.md#web) の Map がそれを読みます。

```
- part of: atask-<番号>
- ブロック: atask-<番号>、T2
```

- 行は `part of:` か `ブロック:`（`blocked by:` も同じ）で始めます。前にリストの記号（`-`・`*`・`+`）があってもかまいません。
  大文字・小文字は区別せず、コロンは全角でも読みます。
- `part of:` は、コロンのすぐ後の番号 1 つを読みます。親には、子のうち何件が完了したかが出ます（cancelled は数えない）。
- `ブロック:` は、その行の `atask-<番号>` 全部と、括弧の外のチケットの名前（`T2`・`API-3` など）を読みます。名前は、同じ親を持ち、
  題名がその名前で始まる項目（`T2. Write the exporter`）を指します。`なし`（`none`）で始まる行は、何も指しません。
- 出るのは、まだ終わっていない相手だけです。ほかには何も変わりません。ステータスは付けたままで、コマンドはこの行を読みません。

## thread

thread は 1 つの作業の名前です。ふつうは、1 つのエージェントのセッションが行う 1 つのタスクで、`web__login` のような名前にします。
thread の項目は、そのセッションとまとめ役のやりとりとして順番に読めます（`atask ls --thread web__login --all`）。
thread は任意で、ただの todo には付けません。

**今の thread** は次の順で決まります。

1. コマンドの `--thread <name>`。
2. `[thread] env` の環境変数（既定 `ATASK_THREAD`）。設定されていて空でないとき。
3. 設定の `[[thread.rules]]` のうち、cwd に当てはまる最初のもの（[設定](configuration.md#thread)）。

どれでも決まらなければ、今の thread はありません。`atask config show` の `thread:` で確かめられます。

| コマンド | 今の thread を使うか |
|----------|----------------------|
| `post`、`keep-open` | 使う。無ければ失敗（終了コード 1） |
| `ls --mine` | 使う。無ければ失敗 |
| `add`、`edit` | 使わない。thread が付くのは `--thread` を書いたときだけ |
| `ls --thread <name>`、`awaiting`、`open-count`、`keep` | 名前を引数で取る |

```console
$ cd web/login/src && atask config show | head -5
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      lead
thread:    web__login
$ cd web/login && ATASK_THREAD=other__thread atask config show | head -5
workspace: ~/work/.atask (found by search)
database:  ~/work/.atask/atask.db
config:    ~/work/.atask/config.toml
role:      lead
thread:    other__thread
```

（どちらも `~/work` から実行。規則は `pattern = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'`、`template = "{repo}__{task}"`。）

thread を作る・閉じるという操作はありません。その名前の項目があるあいだ、thread はあります。セッションを管理する側は、
[`awaiting`・`counts`・`open-count`・`keep`](scripting.md#セッションを管理するスクリプト向けのコマンド) で thread の様子を聞きます。

## 期日

項目には期日を 1 つ付けられます。時刻のない日付です（`--due 2027-01-08`）。「その日までに終わらせる」にも、「その日に見直す」
（例:「この更新は 1 週間待ってから入れる」「上限が戻ったか見る」）にも使います。どちらなのかは題名か説明に書きます。

- `atask ls --due-by today` は、終わっていない項目のうち期日が来たもの・過ぎたものを出します。`--sort due` は期日の早い順に
  並べます（[ls](commands.md#ls)）。
- その日が来ても、ひとりでには何も起きません。知らせは出ず、ステータスも、`atask ls` のふだんの並びも変わりません。
- `atask ls` では `due:2027-01-08` と出ます。

## リンク

項目には、関係するもの（PR・実行・コミット・資料など）へのリンクを何本でも付けられます。リンクはアドレスと、付けたければ短い名前です。

```sh
atask edit 12 --link 'https://github.com/example/web/pull/19 PR 19' --link https://example.com/notes
atask edit 12 --unlink https://example.com/notes
```

- 受けるのは `http` と `https` だけです（画面にそのままリンクとして出せるように）。`javascript:` や `file:` などは断ります。ユーザー名や
  パスワードの入ったアドレス（`https://name:password@…`）も断ります。
- 同じアドレスは 1 本だけです。別の名前でもう一度足すと、名前が変わります。
- リンクは、ものを探すためのものです。何をしたかは [report](#report) に書きます。外に出せない言葉が無いかを調べるのは report だけで、
  リンクは調べません。

## コメント

コメントは 1 つの項目に付き、**誰が**（動かしていた役割）、**いつ**書いたかが残ります。

- `atask comment <n> <text>` で足します。`done -m`・`cancel -m` のメモもコメントになります。
- `atask show <n>` が古い順に出します。`ls` には出ません。
- コメントを足すと項目の `updated_at` が動くので、`ls` の並びと `--since` に効きます。
- コメントは直すことも消すこともできません。

```console
$ atask show 12
atask-12 [done] ログインフォーム
assignee: lead
labels:   done
thread:   web__login
created:  2026-11-30T19:33:40+09:00
updated:  2026-11-30T19:33:41+09:00
closed:   2026-11-30T19:33:41+09:00

PR #5、マージのコミット abc1234

-- lead, 2026-11-30T19:33:41+09:00
確かめた。マージ済み
```

## report

report は、その項目で何をしたか・分かったことです（PR・Release・Actions の run・調べたこと）。あとからその項目の成果を 1 か所で
読むためと、GitHub の PR・issue や文書に背景を**そのまま**貼るためのものです。

| フィールド | 書くこと | 例 |
|------------|----------|----|
| 説明（`body`） | 何をするか | 依頼・作業場所・受け入れ条件 |
| コメント | やりとり | 返事・承認・経過のメモ |
| report | 何をしたか | 「ログインフォームを作った: https://github.com/example/web/pull/19 。分かったこと: セッションの期限は 30 日」 |

- `atask report <n> <text>` で末尾に足します（間に空行 1 つ）。人とセッションが同じ report に足しても消し合いません。`--replace`
  で置き換えます（[report](commands.md#report)）。
- 書く前に、report の全文をエージェントのプラグインの outbound guard と同じ規則で調べます。atask の項目番号・`#` と数字（GitHub の
  PR・issue は URL で書く）・thread 名・`[done]` などの報告の書式・[`[outbound]`](configuration.md#outbound) の言葉は書けません。
  この workspace だけで分かることは、コメントか説明に書きます。
- `atask show` は説明のあとに出します。`ls --grep` は report も探し、`ls`・`show` の `--format json` は report を持ちます。

作業を終えたセッションは、`done` を報告する前に、渡された項目（チケット・依頼の項目）の report に足します
（[複数のセッションで使う](workflow.md)）。

## 日時

日時はローカル時刻で、UTC との差を付けた ISO 8601 で書きます（`2026-11-30T19:32:39+09:00`）。

- `created_at` は変わりません。
- `updated_at` は、フィールドが実際に変わったときと、コメントが付いたときに動きます。
- `closed_at` は、項目が `done` / `cancelled` になった時刻です。それ以外では空（json では `null`）です。
- `atask ls --since <day>` は `updated_at` と比べます。

## しないこと

- **消さない。** 要らなくなった項目は、理由を付けて cancel します。
- **まとめて変えない。** 書き込みは、番号で指した 1 件ずつです（`done`・`cancel` に番号を複数渡しても、1 件ずつ書きます）。何人が同時に書いても、他の人の書き込みを壊しません
  （例外は `keep-open --off` だけで、自分の thread の keep の項目を閉じます）。
- **履歴の表は持たない。** 残るのは、項目の日時とコメントです。DB は、その日の最初の書き込みの前にコピーされます（[バックアップ](configuration.md#バックアップ)）。
