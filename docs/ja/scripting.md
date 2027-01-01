# スクリプトから使う

[English](../en/scripting.md) · ほかのページ: [コマンド](commands.md) · [項目](items.md) ·
[設定](configuration.md) · [役割と制限](roles.md) · [複数のセッションで使う](workflow.md)

スクリプト（やエージェント）が当てにしてよいものです。出力の形式、終了コード、セッションを管理する側のための読み取り専用の 4 つのコマンド。

- [出力の形式](#出力の形式) · [コマンドごとの出力](#コマンドごとの出力)
- [終了コード](#終了コード) · [エラーの出方](#エラーの出方)
- [セッションを管理するスクリプト向けのコマンド](#セッションを管理するスクリプト向けのコマンド) · [複数のプロセスから書く](#複数のプロセスから書く)

## 出力の形式

`--format text|tsv|json` は、すべてのコマンドで使えます（コマンド名の前でも後ろでも）。知らない形式はエラーです（終了コード 1）。

| 形式 | 向き | 補足 |
|------|------|------|
| `text`（既定） | 人 | 見た目は変わることがある。機械で読まない。項目の番号は `atask-12` と書く（`ls` も） |
| `tsv` | shell スクリプト | 1 件 1 行。フィールドはタブ区切り。見出しの行はない。メジャー版の中では列の位置を変えない。新しい列は行の末尾に足すので、左からの番号で読む |
| `json` | プログラム | 2 つの空白で字下げ。`<` `>` `&` はエスケープしない。メジャー版の中ではキーを変えない（足すことはある） |

**tsv のエスケープ。** 1 件が必ず 1 行になるように、フィールドの中の `\`・タブ・改行・CR を `\\`・`\t`・`\n`・`\r` と書きます。

```console
$ atask add 'a	b' -b 'line1
line2 with \ backslash' && atask show 3 --format tsv
3
3	open	0	a\tb				2026-11-30T19:41:30+09:00	2026-11-30T19:41:30+09:00		line1\nline2 with \\ backslash			
```

**空の値。** tsv では、担当者・thread・期日・閉じた日時が空なら空のフィールド、ラベルはコンマでつなぎ、優先度は無ければ `0` です。
json では、終わっていない項目の `closed_at` は `null`、`labels` と `links` はいつも配列、期日は無ければ `""`、優先度は無ければ `0` です。

**リンク**は、tsv では 1 つのフィールドに 1 行 1 本で入ります（間の改行は上のエスケープで `\n`）。1 本は URL と、名前があれば空白のあとに名前です。
json では 1 本が `{"url": "…", "name": "…"}` で、名前が無ければ `""` です。

**日時**は、UTC との差を付けたローカル時刻の ISO 8601 です（`2026-11-30T19:32:39+09:00`）。

## コマンドごとの出力

出力は stdout、エラーと警告は stderr に出ます。

| コマンド | `text` | `tsv` | `json` |
|----------|--------|-------|--------|
| `add`・`post`・`edit`・`done`・`cancel`・`reopen`・`comment`・`report <n> <text>` | 項目の番号 | 同じ | `{"id": 12}` |
| `report <n>` | report（空なら何も出さない） | `番号<TAB>report`（tsv のエスケープつき） | `{"id": 12, "title": "…", "report": "…"}` |
| `keep-open <reason>` | keep の項目の番号 | 同じ | `{"ids": [11], "keep_open": "<理由>", "thread": "<thread>"}` |
| `keep-open --off` | 閉じた項目の番号を 1 行ずつ（無ければ何も出さない） | 同じ | `{"ids": [11], "keep_open": null, "thread": "<thread>"}`（無ければ `"ids": []`） |
| `ls` | 項目 1 件 1 行（[コマンド](commands.md#ls)） | 項目ごとに 12 列 | 項目の配列（`body`・`report` つき） |
| `show` | フィールド・説明・コメント | 1 行（`ls` の最初の 10 列と `body`・`report`・`due`・`links`） | 項目（`body`・`report` と `comments` つき） |
| `awaiting <thread>` | 名前。無ければ何も出さない | `名前<TAB>番号`。無ければ何も出さない | `{"id": 8, "kind": "question", "thread": "…"}`。待っていなければ `id` と `kind` が `null` |
| `counts` | thread ごとに `thread<TAB>数` | 同じ | `[{"thread": "…", "count": 1}, …]` |
| `open-count <thread>` | 数か `-` | 同じ | `{"open": 1, "thread": "…"}`。thread に項目が無ければ `open` が `null` |
| `keep <thread>` | 理由。無ければ何も出さない | 同じ（tsv のエスケープつき） | `{"keep_open": "<理由>", "thread": "…"}`。無ければ `null` |
| `config show` | workspace・役割・thread と、TOML の設定 | `キー<TAB>値` の行: `workspace`・`database`・`config_file`・`config_exists`・`found_by`・`role`・`thread` | それらのキーと `config` |
| `backup` | ファイル | 同じ | `{"file": "…"}` |
| `init` | workspace のディレクトリ | 同じ | 同じ（ただの文字列） |
| `migrate` | 報告 | `キー<TAB>値` の行 | 1 つのオブジェクト |
| `version`・`help` | 文字列 | 同じ | 同じ |

### ls

tsv の 12 列は、この順です。

```
id  status  priority  title  assignee  labels  thread  created_at  updated_at  closed_at  due  links
```

```console
$ atask ls --thread web__login --all --format tsv
7	done	0	ログインフォーム		start	web__login	2026-11-30T19:33:39+09:00	2026-11-30T19:33:39+09:00	2026-11-30T19:33:39+09:00		
8	done	0	初版にパスワードリセットを含めるか	lead	question	web__login	2026-11-30T19:33:39+09:00	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00		
9	done	0	PR 作成	lead	request	web__login	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00		
10	done	0	リセットは次の版で扱うか	carol	question	web__login	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00		
11	done	0	dev サーバー（npm run dev）を動かしている		keep	web__login	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00	2026-11-30T19:33:40+09:00		
12	done	0	ログインフォーム	lead	done	web__login	2026-11-30T19:33:40+09:00	2026-11-30T19:33:41+09:00	2026-11-30T19:33:41+09:00		
```

tsv と json では、題名は切りません（60 文字で切るのは `text` だけ）。json の項目の形は `atask ls --format json` の例（[コマンド](commands.md#ls)）のとおりで、
キーは `id`・`status`・`priority`・`title`・`assignee`・`labels`・`thread`・`due`・`links`・`created_at`・`updated_at`・`closed_at`・`body`・`report` です。

当てはまるものが無いとき、tsv は何も出さず、json は `[]` を出します。どちらも終了コード 0 です。

### show

tsv は 1 行で、`ls` の最初の 10 列に続けて、11 列めに `body`、12 列めに `report`、13 列めに `due`、14 列めに `links` が付きます。コメントは入りません。json は、項目に `comments` の配列（古い順）が付きます。

```console
$ atask show 1 --format json
{
  "id": 1,
  "status": "done",
  "priority": 0,
  "title": "リリースノートを書く (v1.2)",
  "assignee": "",
  "labels": [
    "release"
  ],
  "thread": "",
  "due": "",
  "links": [],
  "created_at": "2026-11-30T19:33:36+09:00",
  "updated_at": "2026-11-30T19:33:37+09:00",
  "closed_at": "2026-11-30T19:33:37+09:00",
  "body": "",
  "report": "",
  "comments": [
    {
      "id": 1,
      "author": "human",
      "body": "下書きは docs/notes.md",
      "created_at": "2026-11-30T19:33:37+09:00"
    },
    {
      "id": 2,
      "author": "human",
      "body": "- 対象: v1.2\n- 締め切り: 金曜",
      "created_at": "2026-11-30T19:33:37+09:00"
    },
    {
      "id": 3,
      "author": "human",
      "body": "公開した",
      "created_at": "2026-11-30T19:33:37+09:00"
    }
  ]
}
```

`author` は、そのコメントを書いた役割です。コメントの `id` はコメントだけの通し番号で、項目の番号ではありません。

## 終了コード

| コード | 意味 | 例 |
|--------|------|-----|
| `0` | できた。することが無かったときも 0（`done` の項目への `done`、終わっていない項目への `reopen`、何も変わらない `edit`、当てはまるものの無い一覧、印の無い `keep-open --off`） | |
| `1` | 使い方か設定の誤り。ほかの分類の無い失敗（ファイルが読めない、DB のエラー）も 1 | 知らないコマンド・フラグ、引数の過不足、知らないステータス・形式、使えないラベル、`-m` の無い `cancel`、空のコメント、`post` / `keep-open` / `ls --mine` で今の thread が決まらない、知らない `post` の名前、壊れた `config.toml`、新しい atask が作った DB |
| `2` | 見つからない | 無い番号の項目 |
| `3` | 状態が合わない | schema version 1〜4 の DB（`atask migrate` を実行する）。終わった項目への `--if open` つきの `resolve` / `close` |
| `4` | policy で拒否 | 役割の deny の一覧、守るラベル（[役割と制限](roles.md)）、`ATASK_DB` と今のディレクトリが食い違うときの書き込み（[設定](configuration.md#atask_db-と今のディレクトリが食い違うとき)） |

```console
$ atask show 999
atask: item atask-999 not found
  hint: list items with: atask ls --all
$ echo $?
2
$ atask resolve 1 --if open
atask: item 1 is already done
  hint: check it with: atask show 1
$ echo $?
3
$ ATASK_ROLE=worker atask cancel 13 -m x
atask: role "worker" may not do cancel (policy.roles.worker.deny)
  hint: ask someone with role lead or designer to do it
$ echo $?
4
```

コマンドが失敗したときは、何も書かれていません（コマンドへの `-h` は 0 で終わります）。

いくつも誤りがあるときは、最初に引っかかった確認でコードが決まります。順番は、引数（1）→ 付け外しするラベルの中の守るラベル（4）→
deny の一覧（4）→ 項目があるか（2）→ 項目の守るラベル（4）です。

## エラーの出方

失敗すると、stderr に 2 行が出ます。stdout には何も出ません。

```
atask: <何が悪いか>
  hint: <どうすればよいか>
```

hint の無いエラーも少しあり、そのときは hint の行は出ません。文は人（とエージェント）が読むためのものです。スクリプトは、文ではなく終了コードで分けてください。

警告は終了コードを変えません（`atask: warning: the daily backup failed (the change is still written): …`）。

## セッションを管理するスクリプト向けのコマンド

エージェントを起動して待つスクリプトが、数秒ごとに呼ぶための 4 つです。書き込みはせず、policy の制限も受けず、どれも小さな問い合わせ 1 つです。
ない thread はエラーにならず、「なし」を終了コード 0 で返すので、待つループに場合分けは要りません。

| 知りたいこと | コマンド | 答え |
|--------------|----------|------|
| どれかのセッションが、返事の要るものを書いたか | `atask counts` | thread ごとの `thread<TAB>数`。返事の要るプリセット（既定は `question`・`request`・`blocker`・`done`）のラベルが付いた項目の数で、今のステータスは問わない。数を覚えておき、**増えたら**新しく書かれた |
| このセッションは返事（か確認）を待っているか | `atask awaiting <thread> --format tsv` | その thread のいちばん新しい項目（keep を除く）が `waiting` / `review` なら `名前<TAB>番号`。そうでなければ何も出さない。名前はプリセットのラベルで、無ければステータス |
| この thread に、返事・確認のまだのものが残っているか | `atask open-count <thread>` | `waiting` と `review` の項目の数。thread に項目が 1 件も無ければ `-`。`open` の項目は数えないので、thread にひも付けた todo が残っていてもセッションは閉じられる |
| セッションを開けたままにするか | `atask keep <thread>` | keep-open の理由。無ければ何も出さない |

ふつうの流れ:

1. セッションが書く（`atask post question …`）→ その thread の `counts` が増える。
2. 管理する側が `awaiting <thread> --format tsv` で名前と番号を読み、項目を見せる（`atask show <番号> --format tsv` か `json`）。
3. 誰かが返事をする（`atask done <番号> -m "<返事>"`）→ `awaiting` は何も出さなくなる（もっと新しい項目が待っていなければ）。
4. セッションを閉じるのは、`open-count` が `0` か `-` で、`keep` が何も出さないときだけ。

```console
$ atask counts
web__login	1
web__readme	0
$ atask awaiting web__login --format tsv
question	8
$ atask open-count web__login
1
$ atask done 8 -m "含めない"
8
$ atask awaiting web__login
$ atask counts
web__login	1
web__readme	0
$ atask open-count web__login
0
```

知っておくこと:

- `awaiting` が見るのは、thread の**いちばん新しい**項目だけです。古い項目がまだ待っていても、それより新しい項目がただの記録（`start`・`decision`）なら、
  `awaiting` は何も出さず、`open-count` は 1 以上のままです。
- どのコマンドも担当者は見ません。別の人に回した項目（`edit -a carol`）も、その thread の返事待ちとして数えます。
- `counts` はラベルを見るので、`atask add -l question --thread …` で作った項目も数えます。一覧には、項目のある thread がすべて出ます（そういうラベルの項目が無ければ `0`）。
- 既定の `text` では、`awaiting` は名前だけを出します。番号が要るなら `tsv` か `json` にします。

[contrib/herdr/](../../contrib/herdr/) に、この 4 つを使った shell の関数（[atask-herdr.sh](../../contrib/herdr/atask-herdr.sh)）と、その出力を確かめるテストがあります。

## 複数のプロセスから書く

- 書き込みは、番号で指した 1 件に対する 1 つのトランザクションです。コマンドをまたいで「読んでから書く」必要が無いので、取り違えが起きません。
- 書き込みは順番待ちになります。ほかの書き込みが終わるのを 5 秒まで待ち、それでもだめならエラーで終わります（終了コード 1）。
- 番号は DB が振るので、2 つのセッションが同時に足しても別の番号になります。次の番号を予想せず、コマンドが出した番号を使ってください。

  ```sh
  n=$(atask post question "どの形式にするか" -b "csv か json")
  ```

- することがすでに済んでいたコマンドは、何も書かずに成功します。`done` はやり直しても安全です。`add` と `post` はそうではなく、2 回実行すると項目が 2 件できます。
