# 役割と制限

[English](../en/roles.md) · ほかのページ: [コマンド](commands.md) · [項目](items.md) ·
[設定](configuration.md) · [複数のセッションで使う](workflow.md) · [スクリプトから使う](scripting.md)

複数のセッションが 1 つの workspace を使うとき、セッションごとに**役割**を持たせ、役割ごとに「してはいけないこと」を設定に書けます。
制限は 2 種類あり、両方が効きます。

- 役割ごとの **deny の一覧**: その役割がいつもできない操作（`[policy.roles.<役割>] deny`）
- **守るラベル**: `guarded` を付けた役割から項目を守るラベル（`[policy] guard_labels`）

これは、うっかりを防ぐためのものです（エージェントが、自分のものでない項目を閉じてしまう、など）。**セキュリティの仕組みではありません。**
役割は環境変数に書いてあるとおりで、atask を実行できる人なら誰でも変えられます。

- [役割](#役割) · [deny の一覧](#deny-の一覧) · [守るラベル](#守るラベル)
- [どの操作がいつ拒否されるか](#どの操作がいつ拒否されるか) · [拒否のときの出力](#拒否のときの出力)
- [抜け道を作らない仕組み](#抜け道を作らない仕組み) · [確かめること](#確かめること)

## 役割

```toml
[identity]
role_env     = "ATASK_ROLE"   # 役割を持つ環境変数（既定）
default_role = "human"        # その変数が無い・空のときの役割（既定）
```

動かしている役割は、`role_env` の環境変数の値、なければ `default_role` です。セッションを起動する側が渡します
（`ATASK_ROLE=worker <エージェントのコマンド>`）。エージェントがすでに同じ用途の変数を持っているなら、その名前を `role_env` に書きます。
コマンドがどの役割で動くかは `atask config show` の `role:` に出ます。

- `[policy.roles.<役割>]` の節が**無い**役割は、守るラベルも含めて何でもできます。まとめ役の役割は、ふつう書かずにおきます。
  書き間違えた役割（`ATASK_ROLE=wroker`）も制限なしになります。
- 読み取りは制限しません（`ls`・`show`・`config show`・`awaiting`・`counts`・`open-count`・`keep`）。
  `init`・`backup`・`migrate` も制限しません。
- 役割は、コメントの書き手としても残ります。

## deny の一覧

```toml
[policy.roles.worker]
deny = ["add", "edit", "done", "cancel", "reopen"]
ask  = "ask the lead (post a request)"     # 任意: 拒否したときに出す hint
```

操作は 9 つで、`"*"` は全部です。知らない名前は設定の誤りになります。

| 操作 | 拒否するもの |
|------|--------------|
| `add` | `atask add` |
| `post` | `atask post` |
| `edit` | `atask edit`（ステータスを含む、どの変更も） |
| `done` | `atask done` と `atask edit -s done` |
| `cancel` | `atask cancel` と `atask edit -s cancelled` |
| `reopen` | `atask reopen` と、`done` / `cancelled` の項目への `atask edit -s <open\|waiting\|review>` |
| `comment` | `atask comment` |
| `keep-open` | `atask keep-open`（理由を書くときも `--off` も） |
| `report` | `atask report <n> <text>` と `--replace`（report を見るのは拒否しない） |

`atask edit -s …` には、`edit` と、代わりになるコマンドの許可の**両方**が要ります。`done` を拒否しておけば、`edit -s done` で抜けることはできません。

`post` と `add` は、わざと別の操作にしています。`add` を拒否された役割も、`post` で報告できます。

## 守るラベル

```toml
[policy]
guard_labels = ["feature"]      # 1 つでも複数でも

[policy.roles.worker]
guarded = true                  # この役割を守るラベルに従わせる
```

守るラベルが付いた項目は、`guarded = true` の役割すべてから**守られます**。

- `guarded` の役割にも、**コメント**と、**review にすること**はできます（`atask edit <n> -s review`。ほかのフラグは付けない。
  項目が終わっていないあいだだけ）。「終わったので確かめてほしい」と伝えるための道です。
- その役割がその項目にできないもの: ほかの `edit` すべて、`done`、`cancel`、`reopen`。
- `guarded` の役割は、どの項目に対しても、守るラベルを**付けることも外すことも**できません（`add -l`・`edit -l`・`edit --unlabel`）。
  名前が守るラベルと同じプリセットでの `post` もできません。
- 守るラベルの無い項目には効きません。そこでは、`guarded` の役割も `deny` の一覧だけで決まります。
- `guarded` でない役割（と、設定に無い役割）には、まったく効きません。
- `guard_labels` が空のあいだは、`guarded = true` は何もしません。

想定している使い方: まとめ役が、自分だけが閉じてよい項目（機能要望など）にラベルを付けます。作業するセッションは、自分の項目は自由に
作る・直す・閉じることができますが、ラベルの付いた項目には、コメントと「確かめてほしい」しかできません。

## どの操作がいつ拒否されるか

下の表は、次の設定で、全部のマスを実際に実行して作りました。

```toml
[identity]
default_role = "lead"            # lead: 下に書いていない → 制限なし

[policy]
guard_labels = ["feature"]

[policy.roles.designer]          # guarded。deny はなし
guarded = true

[policy.roles.worker]            # guarded で、add・cancel・reopen もできない
deny    = ["add", "cancel", "reopen"]
guarded = true

[policy.roles.reporter]          # guarded ではないが、post・comment・keep-open・report しかできない
deny = ["add", "edit", "done", "cancel", "reopen"]
```

✓ = できた。**deny** = その役割の deny の一覧で拒否。**guard** = 守るラベルで拒否。拒否はどれも終了コード 4 で、何も書きません。

| 操作 | 守るラベルの**無い**項目: lead | designer | worker | reporter | 守るラベルの**ある**項目: lead | designer | worker | reporter |
|---|---|---|---|---|---|---|---|---|
| `add`（`-l` に守るラベルなし） | ✓ | ✓ | deny | deny | – | – | – | – |
| `add -l feature` | – | – | – | – | ✓ | guard | guard | deny |
| `post <name>` | ✓ | ✓ | ✓ | ✓ | – | – | – | – |
| `comment`（終わっていない項目・終わった項目） | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `keep-open <reason>`、`keep-open --off` | ✓ | ✓ | ✓ | ✓ | – | – | – | – |
| `report <n> <text>`（report に足す） | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| `report <n> --replace` | ✓ | ✓ | ✓ | ✓ | ✓ | guard | guard | ✓ |
| `edit --title`・`-b`・`-a`・`-p`・`--thread`・`-l other`・`--unlabel other` | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -s open`、`edit -s waiting`（終わっていない項目） | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -s review` だけ（終わっていない項目） | ✓ | ✓ | ✓ | deny | ✓ | **✓** | **✓** | deny |
| `edit -s review` にほかのフラグを足す（`-a lead`・`-l more` など） | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `edit -l feature`、`edit --unlabel feature` | ✓ | guard | guard | deny | ✓ | guard | guard | deny |
| `done`、`edit -s done` | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |
| `cancel` | ✓ | ✓ | deny | deny | ✓ | guard | deny | deny |
| `edit -s cancelled` | ✓ | ✓ | deny | deny | ✓ | guard | guard | deny |
| `reopen`（終わった項目） | ✓ | ✓ | deny | deny | ✓ | guard | deny | deny |
| `edit -s open`、`edit -s review`（終わった項目） | ✓ | ✓ | deny | deny | ✓ | guard | guard | deny |
| `edit --title` など（終わった項目） | ✓ | ✓ | ✓ | deny | ✓ | guard | guard | deny |

読み方:

- **lead**（設定に無い）は、どれも拒否されません。
- **designer**（guarded だけ）は、ラベルの付いた項目でだけ拒否されます（コメントと「review だけ」は別）。ラベルそのものを触るときも拒否されます。
- **worker**（guarded と deny の一覧）は、両方が効きます。designer と同じ拒否に加えて、`add`・`cancel`・`reopen` がどの項目でも拒否されます。
- **reporter**（deny の一覧だけ）は、どの項目でも同じ操作が拒否されます。ラベルの有無は関係ありません。
- 両方の制限に当たるとき、どちらの理由が出るかは確かめる順番（次の節）で決まります。どちらにしても拒否です。
- 実行しても何も変わらないはずのコマンドも拒否されます。`guarded` の役割が、ラベルの付いた項目に、すでに `done` なのに `done` を実行する、
  終わっていないのに `reopen` を実行する、といった場合です。

### 確かめる順番

1. 引数（誤りなら終了コード 1）。
2. 付ける・外すラベルの中に守るラベルがあるか（`add -l`・`edit -l`・`edit --unlabel`・`post` のプリセット名）→ `guarded` の役割なら拒否。
   項目を読む前に確かめるので、無い番号を指していてもこの拒否が出ます。
3. そのコマンドの操作についての deny の一覧（`add`・`post`・`edit`・`done`・`cancel`・`reopen`・`comment`・`keep-open`・`report`）。
4. 項目を読む（番号が無ければ終了コード 2）。
5. 項目に守るラベルがあるか → `guarded` の役割なら拒否。ただし `comment`、`--replace` なしの `report`、終わっていない項目への `edit -s review` だけ、は通す。
6. `edit -s` のとき: ステータスの変更が done・cancel・reopen に当たるなら、その操作についての deny の一覧。

## 拒否のときの出力

内容は stderr に出ます。stdout には何も出ず、何も書かれず（日次のバックアップは別）、終了コードは **4** です。

deny の一覧による拒否:

```console
$ ATASK_ROLE=worker atask add "テスト用の DB に接続できない" -l blocker
atask: role "worker" may not do add (policy.roles.worker.deny)
  hint: ask someone with role lead or designer to do it
$ echo $?
4
```

項目の守るラベルによる拒否:

```console
$ ATASK_ROLE=worker atask done 13 -m "実装した。PR #7"
atask: role "worker" may not done item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
$ ATASK_ROLE=worker atask edit 13 -s review -a lead
atask: role "worker" may not edit item 13: it has the label "feature" (policy.guard_labels)
  hint: comment on the item and set it to review: atask edit 13 --status review
```

守るラベルの付け外しによる拒否:

```console
$ ATASK_ROLE=worker atask edit 13 --unlabel feature
atask: role "worker" may not add or remove the label "feature" (policy.guard_labels)
  hint: ask a role that is not guarded to add or remove the label
```

hint の行は、次の順で決まります。

1. その役割に `ask` があれば、その文（どの種類の拒否でも）:

   ```console
   $ ATASK_ROLE=designer atask done 13
   atask: role "designer" may not done item 13: it has the label "feature" (policy.guard_labels)
     hint: ask the lead: comment on the item and set it to review
   ```

2. 無ければ、deny の一覧による拒否では `ask someone with role <a> or <b> to do it`（既定の役割と、設定にある役割のうち、deny の一覧でその操作を
   許されているもの。守るラベルはここでは考えません）。そういう役割が無ければ `no configured role may do this; change [policy] in config.toml`。
3. 無ければ、守るラベルによる拒否では、上に出ている決まった 2 つの文。

拒否されたセッションがすること: 抜け道を探さずに、hint のとおりにします（その項目にコメントする、review にする、`atask post request …` でまとめ役に頼む）。

## 抜け道を作らない仕組み

`guarded` の役割は、守られた項目に横から手を出せません。

| 試すこと | 結果 |
|----------|------|
| ラベルを外してから閉じる（`edit --unlabel feature`） | 拒否。`guarded` の役割は守るラベルを外せない |
| ステータスで閉じる（`edit -s done`・`edit -s cancelled`） | 拒否。守られた項目に許されるのは `-s review` だけの形 |
| review と一緒に別の変更を入れる（`edit -s review -a me`・`-s review --unlabel …`） | 拒否。review の例外は、フラグが `-s review` だけのときに限る |
| 終わった項目を「review」にして戻す（`done` の項目への `edit -s review`） | 拒否。例外は終わっていない項目に限る |
| ほかの項目にラベルを付けて他人を締め出す・はじめからラベルの付いた項目を作る（`edit -l feature`・`add -l feature`） | 拒否。`guarded` の役割は守るラベルを付けられない |

```console
$ ATASK_ROLE=designer atask add "CSV で書き出せるようにする" -l feature
atask: role "designer" may not add or remove the label "feature" (policy.guard_labels)
  hint: ask the lead: comment on the item and set it to review
$ ATASK_ROLE=designer atask edit 13 -s review          # 項目 13 は done
atask: role "designer" may not edit item 13: it has the label "feature" (policy.guard_labels)
  hint: ask the lead: comment on the item and set it to review
```

`guarded` の役割が守られた項目に**できること**と、まとめ役の側:

```console
$ ATASK_ROLE=worker atask comment 13 "実装した。PR #7"
13
$ ATASK_ROLE=worker atask edit 13 -s review
13
$ atask ls -s review -l feature
atask-13      [review] CSV で書き出せるようにする +feature @lead
$ atask done 13 -m "確かめた。マージ済み"
13
```

セキュリティの境界ではないので、ふさいでいないものもあります。役割の環境変数を変える、`config.toml` を書き換える、DB のファイルを直接書く、です。
それが問題になるなら、エージェントの権限の側で止めてください。

## 確かめること

設定するときの手順です。

1. セッションに役割をどう渡すか（`role_env`）と、変数の無いセッションを何として扱うか（`default_role`）を決めます。既定は、ふつうのシェルの前にいる人の役割にします。
2. 制限する役割だけを書きます。まとめ役の役割は書きません。
3. 制限する役割ごとに `ask` を書きます。拒否されたエージェントが読む文です。
4. `atask config show` を実行して、出てきた `[policy]` の部分を確かめます。ファイルの知らない節とキーは、読み飛ばされ、stderr に警告が出ます
   （[書き間違い](configuration.md#書き間違い)）。
5. 役割ごとに、拒否されるはずのコマンドを 1 つ試して、終了コード 4 を確かめます（`ATASK_ROLE=worker atask done <n>; echo $?`）。
