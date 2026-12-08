<h1 align="center">PixelRow</h1>

<p align="center">
  Arc ブラウザのスペースを参考に、接続とタブをプロジェクトごとにまとめて切り替えられるようにしたデスクトップDBクライアント。
</p>

<p align="center">
  <a href="README.md">English</a> | <b>日本語</b>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/postgres-dark.svg"><img src="docs/logos/postgres.svg" alt="PostgreSQL" title="PostgreSQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mysql-dark.svg"><img src="docs/logos/mysql.svg" alt="MySQL" title="MySQL" width="28" height="28"></picture>
  &nbsp;&nbsp;
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logos/mariadb-dark.svg"><img src="docs/logos/mariadb.svg" alt="MariaDB" title="MariaDB" width="28" height="28"></picture>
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
- **対応データベース**: PostgreSQL、MySQL、MariaDB、CockroachDB、SQLite、Redis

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

初回起動時に、PixelRow は設定例を含む `~/.config/pixelrow/config.toml` を作成します。接続設定を追加して「再読み込み」を押してください。

```toml
[connections.local]
kind = "postgres"       # または "mysql"、"mariadb"、"cockroach"、"sqlite"、"redis"。省略時は postgres
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

> [!WARNING]
> パスワードはこのファイルに平文で保存されます。PixelRow はファイルのパーミッションを `0600`（所有者のみ読み書き可能）に設定して作成し、異なるパーミッションが設定されている場合は読み込みを拒否します。

## ドキュメント

スペース、設定ファイル、クエリ、行の編集、ER 図、ダンプ、読み取り専用の接続、SSH トンネルについてはドキュメントにまとめています。ドキュメントはウェブサイトの一部で、各ページは [website/src/content/docs/docs](website/src/content/docs/docs) にあります(英語)。

サイトとして読むには `npm --prefix website ci` を実行してから `npm --prefix website run dev` を実行します。

## コントリビュート

Issue やプルリクエストを歓迎します。

PostgreSQL、MySQL、MariaDB、CockroachDB、SQLite、Redis のロゴは各権利者の商標であり、データベースの種類を識別する目的で使用しています。詳しくは [internal/app/logos](internal/app/logos/README.md) を参照してください。

## ライセンス

PixelRow は [MIT License](LICENSE) のもとで公開されています。

---

Built with [Claude Code](https://claude.com/claude-code) and Claude Fable.
