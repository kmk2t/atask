# Security policy

[日本語](#日本語)

## Reporting a vulnerability

Please report security problems privately through GitHub:
**Security** tab → **Report a vulnerability** (private vulnerability reporting). Do not open a public issue.

Include the version (`atask version`), what an attacker can do, and the steps to reproduce it.

## Scope

atask is a local command-line tool backed by a SQLite file, plus a Claude Code plugin.

- `atask web` serves a page on localhost, and on the local network only when asked to (with a token in the URL).
  Problems in how it checks the host, origin or token are in scope.
- The per-role limits (`[policy]`) guard against mistakes by cooperating agents; they are not a security boundary.
  Getting around them is not treated as a vulnerability.
- The plugin's outbound check keeps local work details out of text sent to outside services. It is a safety net,
  not a guarantee; missed patterns are bugs, not vulnerabilities.

Only the latest release is supported.

---

## 日本語

### 脆弱性の知らせ方

セキュリティの問題は、GitHub の **Security** タブ → **Report a vulnerability**（private vulnerability reporting）から
非公開で知らせてください。公開の issue にはしないでください。

版（`atask version`）、攻撃する側が何をできるか、再現の手順を書いてください。

### 範囲

atask は SQLite のファイルを使う手元のコマンドと、Claude Code のプラグインです。

- `atask web` は localhost でページを出し、頼んだときだけ（URL にトークンを付けて）同じネットワークにも出します。
  host・origin・トークンの確かめ方の問題は範囲に入ります。
- 役割ごとの制限（`[policy]`）は、協力して動くエージェントのうっかりを防ぐもので、セキュリティの境界ではありません。
  すり抜けは脆弱性として扱いません。
- プラグインの外に出す文の検査は、手元の作業の情報が外のサービスに出るのを防ぐ安全網で、保証ではありません。
  見逃しは不具合として扱います。

対象は最新のリリースだけです。
