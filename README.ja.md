<h1 align="center">treehouse</h1>

<p align="center">
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/ci.yml?style=flat-square&label=CI" /></a>
  <a href="https://github.com/kunchenguid/treehouse/actions/workflows/release.yml"><img alt="Release" src="https://img.shields.io/github/actions/workflow/status/kunchenguid/treehouse/release.yml?style=flat-square&label=Release" /></a>
  <a href="#"><img alt="Platform" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-blue?style=flat-square" /></a>
  <a href="https://x.com/kunchenguid"><img alt="X" src="https://img.shields.io/badge/X-@kunchenguid-black?style=flat-square" /></a>
  <a href="https://discord.gg/Wsy2NpnZDu"><img alt="Discord" src="https://img.shields.io/discord/1439901831038763092?style=flat-square&label=discord" /></a>
</p>

<h3 align="center">ワークツリーの管理を、手間なく。</h3>

<p align="center"><a href="README.md">English</a> · <a href="README.ar.md">العربية</a> · <a href="README.de.md">Deutsch</a> · <a href="README.es.md">Español</a> · <a href="README.fr.md">Français</a> · <strong>日本語</strong> · <a href="README.ko.md">한국어</a> · <a href="README.pt-BR.md">Português (Brasil)</a> · <a href="README.ru.md">Русский</a> · <a href="README.vi.md">Tiếng Việt</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-Hant.md">繁體中文</a></p>

<p align="center">
  <img src="https://raw.githubusercontent.com/kunchenguid/treehouse/main/demo.gif" alt="Treehouse のデモ" width="800" />
</p>

エージェントごとに専用のリポジトリのコピーを用意し、すぐに作業を始められます。

エージェントのセッションごとに新しいワークツリーを作ると、依存関係が未インストールで、ビルドキャッシュも空の状態から始まります。
Treehouse はワークツリーをプールして再利用します。エージェントは準備済みの環境ですぐに作業を始められ、互いの作業に干渉しません。

## インストール

```sh
curl -fsSL https://kunchenguid.github.io/treehouse/install.sh | sh
```

Windows: `irm https://kunchenguid.github.io/treehouse/install.ps1 | iex`. [Nix、Go、ソースからのインストール](docs/install.md)

## 使い方

```sh
$ cd myproject
$ treehouse get -b my-task # 新しいブランチのワークツリーに入る
🌳 Entered worktree at ~/.treehouse/myproject-a1b2c3/1/myproject. Type 'exit' to return.

$ claude                       # 任意のエージェントを実行し、変更を加えてブランチをプッシュする

$ exit                         # ワークツリーを返却する
🌳 Worktree returned to pool.
```

または、すでに使っているエージェントに次のように指示します。

```text
https://github.com/kunchenguid/treehouse から Treehouse をインストールしてください。このリポジトリで起動するエージェントごとに `treehouse get --lease` で専用のワークツリーを取得し、そのエージェントの作業が終わったら返却してください。
```

サブシェルを開かずにパスだけが必要なスクリプトでは、次のようにします。

```sh
path=$(treehouse get --lease)
treehouse return "$path"
```

## できること

- **すぐに使える**：前回の依存関係とビルドキャッシュが残っています。
- **競合しない**：使用中のワークツリーがほかの利用者に割り当てられることはありません。
- **ローカルファイルも引き継げる**：[`.worktreeinclude`](docs/reference.md#seeding-gitignored-files) に、`.env` など Git に無視されるファイルのうちワークツリーにコピーするものを記載し、コミットします。
- **バックグラウンドで動作しない**：デーモンは不要で、コマンドだけで動作します。既定は Git で、Jujutsu は試験的に利用できます。

## しないこと

- 未コミットまたは未マージの作業が残るワークツリーや、別のクローンに属するワークツリーを割り当てません。
- 追跡対象ファイルの未コミットの変更や、追跡対象外かつ無視対象外のファイルを、確認せずに破棄しません。`exit` の前にコミットしてプッシュしてください。返却されたワークツリーはリセットされます。初期コピーされたファイルへの編集は別の場所に保存してください。Treehouse はそれらのコピーを確認せずに削除します。
- `--yes` を付けない限り、`treehouse prune` で何も削除しません。

## ドキュメント

- [リファレンス](docs/reference.md)：すべてのコマンド、フラグ、設定
- [失われたプールの状態を復旧する](docs/reference.md#recovering-missing-pool-state)
- [APFS のコピーオンライト共有](docs/reference.md#apfs-copy-on-write-sharing)
- [設定ファイル](treehouse.toml.example)
- [仕組みと設計の理由](docs/design.md)

## コントリビュート

[CONTRIBUTING.md](CONTRIBUTING.md)

## スターの推移

<a href="https://www.star-history.com/?repos=kunchenguid%2Ftreehouse&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
   <img alt="スター数の推移グラフ" src="https://api.star-history.com/chart?repos=kunchenguid/treehouse&type=date&legend=top-left" />
 </picture>
</a>
