# 複数のセッションで使う

[English](../en/workflow.md) · ほかのページ: [コマンド](commands.md) · [項目](items.md) ·
[設定](configuration.md) · [役割と制限](roles.md) · [スクリプトから使う](scripting.md)

複数のエージェントのセッションと、それをまとめる人（またはセッション）で atask を使うときの設定と、1 つの作業のはじめから終わりまでの流れです。
出力は、下の設定を置いた `~/work` の workspace で実行したものです。

- [3 つの役割](#3-つの役割) · [設定](#設定) · [セッションの起動](#セッションの起動)
- [1 つの作業のはじめから終わりまで](#1-つの作業のはじめから終わりまで)
- [まとめ役だけが閉じる項目](#まとめ役だけが閉じる項目) · [チケット](#チケット)
- [誰が何を実行するか](#誰が何を実行するか)

## 3 つの役割

| 役割 | すること | atask では |
|------|----------|------------|
| **lead**（まとめ役） | 何をするかを決める、質問に答える、承認する、終わった作業を確かめる、項目を閉じる | 制限なし。返事の要るものすべての担当者 |
| **worker**（作業者） | 自分の thread で 1 つの作業をする。報告し、質問し、返事を待つ | post・comment と、自分の項目を直す・終わらせることができる。`add`・`cancel`・`reopen` はできない。守られた項目は直せない・閉じられない |
| **designer**（設計者） | 作業を始める前に、チケットに分ける | worker と同じで、`add`（チケット）・`cancel`・`reopen` もできる |

名前は例です。役割は、セッションを起動するときに渡す文字列なら何でもかまいません。

## 設定

`~/work/.atask/config.toml`:

```toml
[identity]
role_env     = "ATASK_ROLE"
default_role = "lead"

[thread]
env = "ATASK_THREAD"

[[thread.rules]]
pattern  = '^~/work/(?P<repo>[^/_.][^/]*)/(?P<task>[^/]+)'
template = "{repo}__{task}"

[post]
start    = { status = "done" }
decision = { status = "done" }
question = { status = "waiting", assignee = "lead" }
request  = { status = "waiting", assignee = "lead" }
blocker  = { status = "waiting", assignee = "lead" }
done     = { status = "review",  assignee = "lead" }

[policy]
guard_labels = ["feature"]

[policy.roles.worker]
deny    = ["add", "cancel", "reopen"]
guarded = true

[policy.roles.designer]
deny    = []
guarded = true
ask     = "ask the lead: comment on the item and set it to review"
```

- `default_role = "lead"`: ふつうのシェル（人）は lead。セッションには `ATASK_ROLE` を渡します。
- thread の規則があるので、`~/work/<repo>/<task>/` で手で起動したセッションも thread `<repo>__<task>` に入ります
  （セッションを管理する側が `ATASK_THREAD` で渡すのと同じ名前）。
- 返事の要るものはすべて `lead` に割り当てるので、`atask ls -a lead` がまとめ役の一覧になります。
- `feature` が守るラベルです。これが付いた項目を直す・閉じることができるのは lead だけです。

守るラベルを使わず、作業者には報告だけをさせる、きびしい形もあります
（[contrib/herdr/config.example.toml](../../contrib/herdr/config.example.toml) がこの形です）。

```toml
[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]
ask  = "ask the manager (post a request)"

[policy.roles.designer]
deny = ["edit", "done", "cancel", "reopen"]
ask  = "ask the manager (post a request)"
```

## セッションの起動

エージェントを起動する側が、thread と役割を渡します。

```sh
cd ~/work/web/login
ATASK_THREAD=web__login ATASK_ROLE=worker <エージェントのコマンド>
```

エージェントへの指示には、使うコマンド（[誰が何を実行するか](#誰が何を実行するか)の作業者の列）と、
「返事は、自分が書いた項目のコメントとして届く」ことを書いておきます。

atask は何も届けません。みんなで見る一覧です。まとめ役は、見に行く（`atask ls -s waiting,review`）か、
定期的に聞くスクリプト（[スクリプトから使う](scripting.md#セッションを管理するスクリプト向けのコマンド)）で、待っているものに気づきます。
作業者は、自分の項目を読む（`atask show <n>`）か、まとめ役の側の道具が返事を伝えることで、返事を知ります。

## 1 つの作業のはじめから終わりまで

**1. 作業者が着手を書き**、自分で決められないことを質問します。`start` は記録だけ（はじめから `done`）、`question` は lead の返事待ちです。

```console
$ export ATASK_THREAD=web__login
$ ATASK_ROLE=worker atask post start "ログインフォーム"
7
$ printf '%s\n' "1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）" | ATASK_ROLE=worker atask post question "初版にパスワードリセットを含めるか" --body-file -
8
```

**2. まとめ役が、待っているものを見て返事をします。** `done` のメモが返事で、項目のコメントとして残ります。

```console
$ atask ls -s waiting,review
atask-3    P2 [waiting] README の誤字を直す +docs +small @alice (web__readme)
atask-8       [waiting] 初版にパスワードリセットを含めるか +question @lead (web__login)
$ atask ls -a lead
atask-8       [waiting] 初版にパスワードリセットを含めるか +question @lead (web__login)
$ atask show 8
atask-8 [waiting] 初版にパスワードリセットを含めるか
assignee: lead
labels:   question
thread:   web__login
created:  2026-11-30T19:33:39+09:00
updated:  2026-11-30T19:33:39+09:00

1. 含めるか → 推奨: 含めない（メールの送信基盤がまだ無い）
$ atask done 8 -m "含めない"
8
```

まとめ役だけでは答えられない質問は、閉じずに回します（`atask edit <n> -a carol`）。`waiting` のままなので、その thread は返事待ちとして数えられます。

**3. 作業者が、承認の要る手順の前に承認を頼み**、まとめ役が承認します。

```console
$ ATASK_ROLE=worker atask post request "PR 作成" -b "ブランチ: feature/login、確認: make test"
9
$ atask done 9 -m "承認: PR 作成"
9
```

却下も返事です（`atask done 9 -m "まだ。落ちているテストを先に直す"`）。項目を開けたまま返事を書くなら、`atask comment 9 "…"` にして `waiting` のままにします。

続きの質問は、もとの項目を指せます（`--reply-to` が説明に `→ atask-8` を足します）。ここでは、まとめ役が答える前に、新しい質問を別の人に回しています。
セッションから見れば返事待ちのままです。

```console
$ ATASK_ROLE=worker atask post question "リセットは次の版で扱うか" --reply-to 8
10
$ atask edit 10 -a carol
10
$ atask awaiting web__login --format tsv
question	10
$ atask done 10 -m "含めない"
10
```

**4. 動かしたままにするものがあるあいだ**、作業者はそう書きます。セッションを管理する側は、セッションを閉じません。

```console
$ ATASK_ROLE=worker atask keep-open "dev サーバー（npm run dev）を動かしている"
11
$ atask keep web__login
dev サーバー（npm run dev）を動かしている
$ ATASK_ROLE=worker atask keep-open --off
11
```

**5. 作業者が完了を報告します。** その前に、項目（チケット・依頼）を渡されていれば、その項目の [report](items.md#report)
に、したことをそのまま外に出せる形（PR は URL で。項目番号・ローカルのパスは書かない）で足します。完了の報告には、どこに書いたかを
書けます。完了の報告は `review` で作られます（まとめ役が確かめる番）。

```console
$ ATASK_ROLE=worker atask report 3 "ログインフォームを作った: https://github.com/example/web/pull/5"
3
```

```console
$ ATASK_ROLE=worker atask post done "ログインフォーム" -b "PR #5、マージのコミット abc1234"
12
$ atask ls -s review
atask-12      [review] ログインフォーム +done @lead (web__login)
```

**6. まとめ役が確かめて閉じます。**

```console
$ atask done 12 -m "確かめた。マージ済み"
12
```

**thread の全部**を順番に（`--mine` は、そのセッション自身の thread）:

```console
$ ATASK_ROLE=worker atask ls --mine --all
atask-7       [done] ログインフォーム +start
atask-8       [done] 初版にパスワードリセットを含めるか +question @lead
atask-9       [done] PR 作成 +request @lead
atask-10      [done] リセットは次の版で扱うか +question @carol
atask-11      [done] dev サーバー（npm run dev）を動かしている +keep
atask-12      [done] ログインフォーム +done @lead
```

この thread には `waiting` も `review` も残っておらず、keep-open も無いので、セッションを閉じられます。

```console
$ atask open-count web__login
0
$ atask keep web__login
```

作業者が困ったときは、`blocker` を書いて（やりたいこと・コマンド・失敗した理由・影響）、できる作業を続けます。

```console
$ ATASK_ROLE=worker atask post blocker "テスト用の DB に接続できない" --thread web__export
14
```

## まとめ役だけが閉じる項目

まとめ役は、自分だけが閉じてよい項目（ここでは機能要望）に、守るラベルを付けます。作業者と設計者は、それを読む・コメントする・
「確かめてほしい」と伝えることができ、ほかのことはできません。

```console
$ atask add "CSV で書き出せるようにする" -l feature -a lead
13
$ ATASK_ROLE=worker atask done 13 -m "実装した。PR #7"
atask: role "worker" may not done item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
$ ATASK_ROLE=worker atask comment 13 "実装した。PR #7"
13
$ ATASK_ROLE=worker atask edit 13 -s review
13
$ atask ls -s review -l feature
atask-13      [review] CSV で書き出せるようにする +feature @lead
$ atask show 13
atask-13 [review] CSV で書き出せるようにする
assignee: lead
labels:   feature
created:  2026-11-30T19:33:41+09:00
updated:  2026-11-30T19:33:41+09:00

-- worker, 2026-11-30T19:33:41+09:00
実装した。PR #7
$ atask done 13 -m "確かめた。マージ済み"
13
```

ラベルの無い項目は自由です。作業者が自分で直し、自分で終わらせます。

```console
$ ATASK_ROLE=worker atask edit 14 -a lead -p 1
14
$ ATASK_ROLE=worker atask done 14 -m "接続先の設定を直した"
14
```

決まりの全部と、全部の操作の表は[役割と制限](roles.md)にあります。

## チケット

atask にチケットという種類はありません。チケットは、説明に設計を頼んだ項目の番号（`part of: atask-18`）を書いた項目で、
1 回の検索で設計のチケットが全部出ます。ラベルはほかの項目と同じく、たいていは作業する repo を付けます。順番は説明に書き
（`ブロック: T1`）、先のチケットを待つものはステータス `blocked`（`[status]` で足す parked のステータス。
[設定](configuration.md#status)）にし、open のものが着手してよいものです。

下の例では、依頼の項目が 18 番です。設計者がチケット 1 枚ごとに項目を 1 件足し（長い説明はファイルから。`--body-file t1.md`）、
まとめ役が依頼のチケットを一覧にして、T1 をセッションに渡します（担当者と thread を入れる）。作業者は review にして
「終わったので確かめてほしい」と伝え、まとめ役が閉じて、次のチケットを open にします。`--grep` は文字列の一部でも当たるので、
番号は全部の桁で書きます。

```console
$ atask add "CSV に書き出す" -l web
18
$ ATASK_ROLE=designer atask add "T1. 書き出しの形式を決める" -l web -b "- part of: atask-18"
19
$ ATASK_ROLE=designer atask add "T2. 書き出しを実装する" -l web -s blocked -b "- part of: atask-18
- ブロック: T1"
20
$ atask ls --grep "part of: atask-18"
atask-19      T1. 書き出しの形式を決める +web
$ atask ls --grep "part of: atask-18" --all
atask-20      [blocked] T2. 書き出しを実装する +web
atask-19      T1. 書き出しの形式を決める +web
$ atask edit 19 -a worker --thread web__export-format
19
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask ls --mine
atask-19      T1. 書き出しの形式を決める +web @worker
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask post start "書き出しの形式"
21
$ ATASK_ROLE=worker ATASK_THREAD=web__export-format atask edit 19 -s review
19
$ atask open-count web__export-format
1
$ atask ls -s review
atask-19      [review] T1. 書き出しの形式を決める +web @worker (web__export-format)
$ atask done 19 -m "PR #9、マージのコミット def5678"
19
$ atask open-count web__export-format
0
$ atask edit 20 -s open
20
$ atask ls --grep "part of: atask-18"
atask-20      T2. 書き出しを実装する +web
```

thread の付いた項目が `review` だと、その thread のものとして数えられます。まとめ役が閉じるまで、`open-count` は 0 になりません。

## 誰が何を実行するか

| | まとめ役 | 作業者・設計者 |
|---|----------|----------------|
| やることを見る | `atask ls -a lead`、`atask ls -s waiting,review` | `atask ls --mine --all`（自分の thread を順番に） |
| 始める | `atask add "<題名>" -a <担当> -l <ラベル>`（todo）。守る項目には `-l feature` | `atask post start "<タスク名>"` |
| 自分で決めたことを残す | | `atask post decision "<何を>" -b "<なぜ>"` |
| 質問する | | `atask post question "<件名>" --body-file -`（推奨の回答つきで） |
| 承認を頼む | | `atask post request "<何を>" -b "<詳細>"` |
| 困ったと伝える | | `atask post blocker "<何に>" --body-file -` |
| 返事をする | `atask show <n>` で読み、`atask done <n> -m "<返事>"` | 読む: `atask show <n>` |
| 回す | `atask edit <n> -a <担当>` | |
| 書き足す | `atask comment <n> "<本文>"` | `atask comment <n> "<本文>"` |
| セッションを開けたままにする | `atask keep <thread>` で読む | `atask keep-open "<理由>"`、止めたら `atask keep-open --off` |
| したことを残す | `atask report <n> "<文>"` | 渡された項目に `atask report <n> "<文>"`（完了を報告する前） |
| 完了を報告する | | `atask post done "<タスク名>" -b "<結果>"`。守られた項目には `atask comment <n> "<結果>"` と `atask edit <n> -s review` |
| 確かめて閉じる | `atask ls -s review`、`atask done <n> -m "<確かめたこと>"` | |
| やめる | `atask cancel <n> -m "<理由>"` | 設計者: `atask cancel <n> -m "<理由>"`（守られていない項目） |
| 戻す | `atask reopen <n>` | 設計者: `atask reopen <n>`（守られていない項目） |

[contrib/herdr/](../../contrib/herdr/) は、この形の上に作ったセッション管理の例です。タスクごとに端末のタブでエージェントを起動し、
何か書いたセッションを待ち、`open-count` が `0` で `keep` が空になったら閉じます。
