<p align="center">
  <img src="resources/icon.png" alt="" width="96" height="96">
</p>

<h1 align="center">PixelRow</h1>

<p align="center">
  Arc ブラウザのスペースを参考に、接続とタブをプロジェクトごとにまとめて切り替えられるようにしたデスクトップDBクライアント。
</p>

<p align="center">
  <a href="README.md">English</a> | <b>日本語</b>
</p>

<p align="center">
  <a href="https://github.com/v420v/pixelrow/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/v420v/pixelrow/ci.yml?branch=main&style=flat&label=CI" alt="CI" height="28"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/v420v/pixelrow?style=flat&color=4a6fe3" alt="License: MIT" height="28"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/v420v/pixelrow?style=flat&color=4a6fe3" alt="Go version" height="28"></a>
  <a href="https://awesomemygo.dev/apps/pixelrow"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo" height="28"></a>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/postgres-dark.svg"><img src="docs/logos/postgres.svg" alt="PostgreSQL" title="PostgreSQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mysql-dark.svg"><img src="docs/logos/mysql.svg" alt="MySQL" title="MySQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mariadb-dark.svg"><img src="docs/logos/mariadb.svg" alt="MariaDB" title="MariaDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/tidb-dark.svg"><img src="docs/logos/tidb.svg" alt="TiDB" title="TiDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/cockroach-dark.svg"><img src="docs/logos/cockroach.svg" alt="CockroachDB" title="CockroachDB" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/sqlite-dark.svg"><img src="docs/logos/sqlite.svg" alt="SQLite" title="SQLite" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/redis-dark.svg"><img src="docs/logos/redis.svg" alt="Redis" title="Redis" width="28" height="28"></picture>
</p>

<p align="center">
  <img src="docs/query.png" alt="クエリを実行中の PixelRow。左に接続のツリー、エディタの下に結果が並ぶ" width="900">
</p>

## PixelRow とは

複数のプロジェクトを並行して進める中で、データベース接続やタブをプロジェクトごとに整理したいと思い、自分用に開発したデータベースクライアントです。

プロジェクトごとに、接続とタブをまとめた「スペース」を用意しています。サイドバーをスワイプすることでスペースを切り替えられます。

### 主な機能

- **スペース**: プロジェクトごとに接続とタブをまとめて管理できます。サイドバーをスワイプしてプロジェクトを切り替えると、接続とタブも一緒に切り替わります。
- **読み取り専用**: `readonly = true` が設定された接続では、書き込み操作を拒否します。意図しないデータの変更を防ぎます。
- **対応データベース**: PostgreSQL、MySQL、MariaDB、TiDB、CockroachDB、SQLite、Redis

<p align="center">
  <img src="docs/spaces.png" alt="サイドバーがスペース Storefront からスペース Support へ滑って戻り、タブと色も一緒に変わる" width="900">
</p>

## はじめに

[Go](https://go.dev/dl/) 1.27 以降が必要です。

```sh
git clone https://github.com/v420v/pixelrow.git
cd pixelrow
go tool mygo dev      # 自動リロード付きで起動
go tool mygo build    # build/ にアプリをビルド
```

サイドバー上部の + から接続を追加できます。そこで作った接続は設定ファイルとは別に保存され、パスワードは macOS ではキーチェーンに、Linux ではデスクトップのキーリングに入ります。

または、初回起動時に PixelRow が設定例つきで作成する `~/.config/pixelrow/config.toml` に書き、「再読み込み」を押してください。

```toml
[connections.local]
kind = "postgres"       # または "mysql"、"mariadb"、"tidb"、"cockroach"、"sqlite"、"redis"。省略時は postgres
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

> [!WARNING]
> このファイルに書いたパスワードは平文で保存されます。PixelRow はファイルのパーミッションを `0600`（所有者のみ読み書き可能）に設定して作成し、パスワードまたはパスフレーズが書かれている場合は、異なるパーミッションが設定されていると読み込みを拒否します。

## ベンチマーク

M1 MacBook(メモリ 8 GB、macOS 26.3)で 2026-12-31 に計測しました。どの項目も小さいほど良い値です。

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/benchmarks-dark.svg"><img src="docs/benchmarks.svg" alt="4つのアプリの、ウィンドウが出るまでの時間、起動の CPU 時間、待機中のメモリの棒グラフ。3つとも PixelRow が最小" width="900"></picture>
</p>

### 起動

| アプリ | バージョン | サイズ | ウィンドウが出るまで | CPU 時間 | メモリのピーク | 待機中のメモリ |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| PixelRow | 0.2.0 | 22 MB | 214 ms | 0.18 秒 | 69 MB | 46 MB |
| DBeaver | 26.3.0 | 204 MB | 3,210 ms | 10.04 秒 | 455 MB | 347 MB |
| Sequel Ace | 6.1.0 | 25 MB | 1,105 ms | 1.07 秒 | 96 MB | 94 MB |
| TablePlus | 27.6.2 | 479 MB | 716 ms | 0.84 秒 | 60 MB | 59 MB |

接続を開かずに5回起動した中央値です。

### 20万行へのクエリ

| アプリ | 読み込んだ行数 | メモリ | スクロールの CPU 時間 |
| --- | ---: | ---: | ---: |
| PixelRow | 1,000 | 96 MB | 5.73 秒 |
| DBeaver | 200 | 469 MB | 8.70 秒 |
| Sequel Ace | 200,000 | 140 MB | 4.87 秒 |
| TablePlus | 200,000 | 373 MB | 6.13 秒 |

ローカルの MySQL に初期設定のまま `SELECT *` を実行し、結果を20秒スクロールしました。読み込む行数がアプリごとに違うので、メモリは同じ仕事量の比較ではありません。

計測スクリプトは [dev/bench](dev/bench) にあります。

## ドキュメント

ドキュメントは [pixelrow.app/docs](https://pixelrow.app/docs/) にあります(英語)。

## コントリビュート

Issue やプルリクエストを歓迎します。

PostgreSQL、MySQL、MariaDB、TiDB、CockroachDB、SQLite、Redis のロゴは各権利者の商標であり、データベースの種類を識別する目的で使用しています。詳しくは [internal/app/logos](internal/app/logos/README.md) を参照してください。

## ライセンス

PixelRow は [MIT License](LICENSE) のもとで公開されています。

---

Built with [Claude Code](https://claude.com/claude-code) and Claude Fable.
