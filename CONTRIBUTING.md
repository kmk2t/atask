# Contributing

[日本語](#日本語)

Thank you for your interest in atask. Please read this before you spend time on a change.

## Pull requests are not accepted

atask is maintained by a single person, and **pull requests from outside contributors are not accepted**. The
repository only lets collaborators open pull requests, so the "New pull request" button will not work for you.
This is to keep the review load and spam at zero, not a judgement on any change.

You are welcome to fork the repository and change it for your own use under the [MIT license](LICENSE).

## Reporting a bug

Open an issue with:

- `atask version` and your OS
- the commands you ran and what they printed (remove anything private: paths, names, tokens)
- what you expected instead

A fix, if one is made, is written in this repository; please do not attach patches.

## Security problems

Do not open a public issue. Follow [SECURITY.md](SECURITY.md).

## Installing

```sh
go install github.com/kmk2t/atask/cmd/atask@latest
```

No `GOPRIVATE`, token or `gh` setup is needed. The Claude Code plugin is added with:

```sh
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

## Dependencies

For maintainers. Dependabot (`.github/dependabot.yml`) updates the Go modules and the actions once a week (on
Monday), and only versions published at least 7 days before (security updates come at once).
`.github/workflows/dependabot-auto-merge.yml` merges every update, major ones too, once the required checks pass;
no pull request of Dependabot is left open for a person. A pull request of Dependabot (its author) that changes
only `go.mod` and `go.sum` runs only `license-check.yml`: the job of `ci.yml` skips its steps (the list of files
comes from the API) and passes. Any other pull request of Dependabot, such as an update of the actions, runs all of
CI. Each ecosystem gets one pull request for its patch and minor updates and one for its major updates, so a major
update can be found and reverted on its own.

A dependency that breaks something is found by `release-check.yml` (the tests and the plugin checks), which the
Release workflow runs before it makes a tag, or by CI on the next pull request. When Release
fails on one, find it in `git log` since the latest tag, fix the code for it or pin it back on `main` in a pull
request (its CI runs), and run Release again.

---

## 日本語

atask に関心を持ってくださってありがとうございます。変更に時間を使う前に読んでください。

### pull request は受け付けません

atask は 1 人で保守していて、**外からの pull request は受け付けません**。pull request を作れるのは collaborator
だけに設定してあるので、「New pull request」は使えません。レビューの負担とスパムを無くすためで、変更の中身の良し悪しとは
関係ありません。

fork して手元で使うように変えるのは自由です（[MIT ライセンス](LICENSE)）。

### 不具合の知らせ方

issue に次を書いてください。

- `atask version` と OS
- 実行したコマンドと出力（パス・名前・トークンなど、外に出したくないものは消してから）
- 本来どうなってほしかったか

直すときはこのリポジトリの中で直します。パッチは添付しないでください。

### セキュリティの問題

公開の issue にはせず、[SECURITY.md](SECURITY.md#日本語) の方法で知らせてください。

### 入れ方

```sh
go install github.com/kmk2t/atask/cmd/atask@latest
```

`GOPRIVATE`・トークン・`gh` の設定は要りません。Claude Code のプラグインは次のとおりです。

```sh
claude plugin marketplace add kmk2t/atask
claude plugin install atask@atask
```

### 依存の更新

保守する人向けです。Dependabot（`.github/dependabot.yml`）が Go のモジュールと actions を週 1 回（月曜）、公開から 7 日たった版に
上げます（セキュリティの更新は待たずに来ます）。更新は major も含めて、必須チェックが通ったら
`.github/workflows/dependabot-auto-merge.yml` がマージします（人が見るために開けたまま残す pull request はありません）。
作成者が Dependabot で、`go.mod` と `go.sum` だけを変える pull request では `license-check.yml` だけを回し、`ci.yml` の
job は step を飛ばして通ります（ファイルの一覧は API で取ります）。actions の更新など、それ以外の Dependabot の
pull request は CI を全部回します。ecosystem ごとに patch・minor と major を別の pull request にするので、major の更新は
それだけで見つけて戻せます。

依存の更新で壊れたものは、Release の workflow がタグを作る前に回す `release-check.yml`（テスト・プラグインの検査）か、
次の pull request の CI で見つかります。Release が落ちたら、前のタグからの `git log` で原因の更新を探し、
`main` へ pull request（CI が回ります）でコードを直すか版を戻してから、Release をもう一度回します。
