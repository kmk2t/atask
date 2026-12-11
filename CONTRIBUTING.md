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
