<h1 align="center">PixelRow</h1>

<p align="center">
  Go で書かれた軽量なデスクトップ向けデータベースクライアント。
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

> [!NOTE]
> PixelRow はまだ小さく、これから育てていく段階です。開発は macOS で行っており、ビルド済みの配布物はまだありません。仕様も変わっていきます。

## 機能

- **接続**: PostgreSQL、MySQL、MariaDB、CockroachDB、SQLite、Redis に対応します。複数を同時に開けて、それぞれが自分のタブを持ちます。接続は TOML ファイルから読み込みます。
- **スペース**: プロジェクトごとの接続を専用のスペースにまとめられます。スペースはそれぞれタブと色を持ち、横スワイプで隣のスペースへ移れます。
- **検索**: 接続、データベース、テーブルの名前でツリーを絞り込めます。
- **SQL エディタ**: シンタックスハイライトと、テーブル、カラム、エイリアスの補完があります。
- **クエリの実行**: <kbd>Cmd</kbd>+<kbd>Enter</kbd> で選択範囲またはカーソル位置の文を、<kbd>Cmd</kbd>+<kbd>Shift</kbd>+<kbd>Enter</kbd> で全体を実行します。どちらもエディタの上にボタンがあります。クエリは 1 回だけ実行して最後まで読み、先頭の 1000 行を、全体の行数と一緒に表示します。実行中のクエリはキャンセルできます。
- **複数の結果**: 複数の文をまとめて実行すると、文ごとの結果がそれぞれのタブに表示されます。
- **履歴**: アプリを起動してからその接続で実行したクエリと、それぞれの結果を一覧でき、エディタに戻せます。履歴はメモリ上にだけあり、アプリを終了すると消えます。
- **テーブル**: データ、カラム、インデックス、外部キー、DDL を表示します。行は主キーのカラムで並べ、スクロールに合わせて 100 行ずつ読みます。行の上の欄に `WHERE age > 20` のような条件を書いて(エディタと同じく SQL の色分けと補完が効きます) <kbd>Enter</kbd> を押すと、条件に合う行だけを読みます。その上のボタンか <kbd>Cmd</kbd>+<kbd>Enter</kbd> で読み直せます。欄の右端のボタンで、表示している行を読み込むクエリの全体を表示してコピーできます。主キーのあるテーブルでは、セルと行を編集できます。
- **並べ替え**: カラムのヘッダーをクリックするとそのカラムで行を並べ替え、もう一度クリックすると逆順になります。テーブルの行は、その順序でデータベースから読み直して並べ替えます。クエリの結果は、読み込んだ行をそのまま並べ替えます。どちらの場合も `NULL` はすべての値の後ろに、降順では先頭に来ます。
- **外部キー**: テーブルの行で外部キーのセルにポインタを合わせ、現れる矢印を押すと、参照先の行が開きます。
- **値パネル**: グリッドの 1 行には収まらないセルの値を、行の横に全文で表示します。JSON は整形してハイライトします。
- **コピーとエクスポート**: 選んだセルを <kbd>Cmd</kbd>+<kbd>C</kbd> でコピーして表計算ソフトに貼り付けられます。メニューからは CSV や JSON としてもコピーできます。エクスポートは行を CSV または JSON ファイルに書き出します。テーブルでは、その条件と順序のまますべての行を専用のセッションで読んで書き出し、クエリの結果では、表示している行を書き出します。
- **ダイアグラム**: スキーマ全体、または 1 つのテーブルとそれを参照するものの ER 図を描きます。
- **ダンプと SQL ファイル**: `pg_dump`、`mysqldump`、`mariadb-dump`、`sqlite3` でダンプし、`psql`、`mysql`、`mariadb`、`sqlite3` で SQL ファイルを実行します。
- **SSH トンネル**: 踏み台の先にあるデータベースへ、お使いの `ssh` を通して接続します。
- **色と読み取り専用**: 接続に色を付けたり、アプリから書き込めないようにしたりできます。
- **言語**: 英語と日本語。

<p align="center">
  <img src="docs/diagram.png" alt="スキーマの ER 図" width="900">
</p>

## はじめに

[Go](https://go.dev/dl/) 1.27 以降が必要です。

```sh
git clone https://github.com/v420v/pixelrow.git
cd pixelrow
go tool mygo dev      # 実行する。コードを変えると読み込み直す
go tool mygo build    # アプリとして build/ にパッケージする
```

初回の起動時に、PixelRow はコメント付きの例が入った `~/.config/pixelrow/config.toml` を作ります。接続を書き足して「再読み込み」を押してください。

```toml
[connections.local]
kind = "postgres"       # または "mysql"、"mariadb"、"cockroach"、"sqlite"、"redis"。省略すると postgres
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

接続先が手元になければ、リポジトリの `compose.yaml` を使えます。PostgreSQL サーバー 2 つ、MySQL、MariaDB、CockroachDB、Redis の各サーバーと SQLite のファイルが、さまざまな種類のテーブルを入れた状態で用意され、それらへの接続を書いた設定ファイルも付いています。

```sh
docker compose up -d --wait
chmod 600 dev/pixelrow/config.toml
XDG_CONFIG_HOME="$PWD/dev" go tool mygo dev
```

`docker compose up -d` を実行するたびに、その間に何をしていても、データベースは元のデータに戻ります。

## 設定

設定ファイルは `$XDG_CONFIG_HOME/pixelrow/config.toml`、なければ `~/.config/pixelrow/config.toml` です。`[connections.<名前>]` のテーブル 1 つが 1 つの接続になります。

SQLite のデータベースはファイルなので、接続には `host` の代わりに `path` を書きます。

```toml
[connections.notes]
kind = "sqlite"
path = "~/Documents/notes.db"   # / や ~ で始まらないパスは、設定ファイルのフォルダからの相対パス
```

ファイルはあらかじめ存在している必要があります。パスを書き間違えても、PixelRow がその場所に新しいデータベースを作ることはありません。

> [!WARNING]
> パスワードはこのファイルに平文で保存されます。PixelRow はこのファイルを本人だけが読める権限（`0600`）で作り、それ以外の権限では読み込みを拒否します。

### 言語

PixelRow は、対応している言語であればシステムの言語に従い、それ以外では英語で表示します。言語を指定するには、ファイルの先頭、最初のテーブルより上に書きます。

```toml
language = "ja"   # または "en"
```

翻訳されるのは画面の文言です。データベース自身の言葉はそのまま表示されます。設定ファイルの誤りを知らせるメッセージと、ダンプや SQL ファイルの実行に使うプログラムの出力も、英語のままです。

### スペース

`space` を書くと、その接続は同じスペースの接続と一緒にサイドバーの 1 ページにまとまります。プロジェクトごとに接続をまとめておけます。

```toml
[connections.shop]
space = "Acme Shop"
host = "127.0.0.1"

[connections.shop-staging]
space = "Acme Shop"
host = "staging.example.com"
```

- サイドバーを横にスワイプするか、下のドットを押すと、別のスペースへ移ります。見出しには表示中のスペースの名前が出ます。
- スペースは、ファイルに最初に現れた順に並びます。`space` のない接続は専用の 1 ページにまとまり、先頭に来ます。
- 検索は、表示中のスペースの中を探します。
- スペースはそれぞれ自分のタブを持ちます。タブバーには表示中のスペースの接続のタブが並び、スペースに戻ると最後に表示していたタブが出ます。別のスペースの接続でタブを開くと、そのスペースへ移ります。
- ほかのスペースのタブと接続は開いたままで、クエリも実行され続けます。
- ツリーの上のほうきのボタンは、表示中のスペースのタブを閉じます。コミットしていない編集があるタブは残ります。

`[spaces.<名前>]` のテーブルで、スペースに色を付けられます。複数の色を書くとグラデーションになります。

```toml
[spaces."Acme Shop"]
color = "#2f9461"

[spaces.Blog]
colors = ["#4a6fe3", "#c026d3", "#f97316"]
```

スペースを表示している間、その色がサイドバー、タブバー、結果の下のステータス行を染めます。色相は指定のまま、明るさはテーマに合わせるので、文字は色のないときと同じように読めます。サイドバーが隣のスペースへ滑るときは、色も隣のスペースの色へ溶け込みます。テーブルのないスペースは、テーマの色のままです。

### Redis

Redis にはテーブルも SQL もないので、PixelRow はそれらを持つものの形に合わせて表示します。

```toml
[connections.cache]
kind = "redis"
host = "127.0.0.1"
password = "secret"   # サーバーにユーザーがある場合は user も書く
database = "0"        # 最初に開くデータベースの番号
```

- ツリーには、キーの入っている番号付きのデータベースが `db0` から並び、それぞれの下にキーの先頭部分が並びます。`user:*` は `user:1` や `user:2:name` など、`user:` で始まるすべてのキーを表します。`*` はすべてのキーです。
- 項目を開くと、キーの一覧が、型、残りの秒数、持っているデータの量、値の先頭と一緒に表示されます。キーは `SCAN` で先頭の 1000 件を読みます。エクスポートはすべてを書き出します。
- クエリには、`redis-cli` が受け付ける形のコマンドを 1 行に 1 つ書きます。例: `HGETALL user:7`。空白を含むものは引用符で囲みます。<kbd>Cmd</kbd>+<kbd>Enter</kbd> は、カーソルのある行のコマンドだけを実行します。コマンドの末尾の `;` は書いてもよく、無視されます。
- `SHOW KEYS [パターン] [IN データベース]` は PixelRow 独自のコマンドで、ツリーの項目を開いたときに実行されるのはこれです。クエリとして書いた場合も最初の 1000 個のキーで読み込みを止め、ステータス行にその旨を表示します。
- `readonly = true` の接続では、各コマンドが何をするかをサーバーに問い合わせ、読み取るだけのものだけを実行します。スクリプトは何でもできてしまうため、拒否します。

キーをグリッドで編集することはできず、ダンプもありません。コマンドを使ってください。Cluster と Sentinel にはまだ対応していません。

### 色と読み取り専用

```toml
[connections.production]
host = "db.example.com"
user = "app"
password = "secret"
database = "app"
color = "#dc2626"       # #rgb または #rrggbb
readonly = true
```

### オプション

接続時にドライバが受け付けるそのほかの項目は、`options` テーブルにドライバ自身の名前で書きます。

```toml
[connections.production.options]
sslmode = "verify-full"
sslrootcert = "~/certs/ca.pem"
connect_timeout = 10
statement_timeout = "30s"
```

- **PostgreSQL** と **CockroachDB**: [pgx](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#ParseConfig) が知っている[接続パラメータ](https://www.postgresql.org/docs/current/libpq-connect.html#LIBPQ-PARAMKEYWORDS)です。`sslmode`、`sslrootcert`、`sslcert`、`sslkey`、`connect_timeout`、`target_session_attrs` などがあります。それ以外の名前は、`search_path` や `statement_timeout` のようなセッションの設定として扱われます。
- **Redis**: `tls` に `true` を書きます。`skip-verify` にすると、証明書を検証せずに暗号化します。
- **SQLite**: `busy_timeout` や `journal_mode` などの [PRAGMA](https://sqlite.org/pragma.html) です。外部キーは、`foreign_keys = "off"` と書かない限り検査されます。
- **MySQL** と **MariaDB**: [Go ドライバのパラメータ](https://github.com/go-sql-driver/mysql#parameters)です。`tls`（`true`、`skip-verify`、`preferred`）、`charset`、`collation`、`timeout` などと、証明書ファイルを指す `ssl-ca`、`ssl-cert`、`ssl-key` があります。それ以外の名前は、`sql_mode` のようなセッションのシステム変数として扱われます。

ダンプと SQL ファイルの実行も同じオプションで接続します。ただし MySQL と MariaDB のプログラムが受け付けるのは TLS に関するものだけで、証明書の検証には `ssl-ca` が必要です。`host`、`port`、`user`、`password`、`database` は接続そのものに書き、`readonly` をここから外すことはできません。

### SSH トンネル

`host` には、SSH サーバーから見たデータベースを書きます。

```toml
[connections.production]
host = "db.internal"
user = "app"
password = "secret"
database = "app"

[connections.production.ssh]
host = "bastion.example.com"
user = "me"
port = 22                     # 省略すると ssh 自身の既定値
key = "~/.ssh/id_ed25519"     # 省略すると ssh が鍵を選ぶ
passphrase = "..."            # 鍵にパスフレーズがある場合
password = "..."              # サーバーがパスワードも求める場合
```

`~/.ssh/config` に設定済みのホストなら、`ssh = "bastion"` の 1 行で済みます。サーバーのホスト鍵は既知である必要があるので、新しい踏み台には先にターミナルから一度接続しておいてください。

### ツール

PixelRow は `pg_dump`、`psql`、`mysqldump`、`mysql`、`mariadb-dump`、`mariadb`、`sqlite3`、`ssh` を、`PATH` と、Homebrew、Postgres.app、Nix の通常の場所から探します。見つからないときは、場所を指定してください。

```toml
[tools]
pg_dump = "/opt/homebrew/opt/libpq/bin/pg_dump"
psql = "/opt/homebrew/opt/libpq/bin/psql"
mysqldump = "/opt/homebrew/opt/mysql-client/bin/mysqldump"
mysql = "/opt/homebrew/opt/mysql-client/bin/mysql"
mariadb-dump = "/opt/homebrew/opt/mariadb/bin/mariadb-dump"
mariadb = "/opt/homebrew/opt/mariadb/bin/mariadb"
sqlite3 = "/opt/homebrew/opt/sqlite/bin/sqlite3"
```

CockroachDB は `pg_dump` でダンプし、SQL ファイルは `psql` で実行します。`pg_dump` は、サーバーが自分のものとして名乗る PostgreSQL のバージョン以上である必要があります。CockroachDB 26 では 18 です。`pg_dump` に応答できないほど古いサーバーはダンプできません。こうして取ったダンプを実行するときは「文が失敗しても続行する」にチェックを入れてください。ダンプはスキーマ `public` を作ろうとしますが、それはすでに存在するためです。ハッシュシャードインデックスはダンプから復元されず、ダンプに自分が作るものを削除させることもできません。

SQLite のダンプと SQL ファイルの実行には、`sqlite3` 3.37 以降を使います。macOS に付属しています。`sqlite3` はセーフモードで動くので、ファイルからプログラムを実行したり、別のデータベースを開いたりはできません。失敗したファイルが取り消されるのは、ダンプがそうするように、ファイル自身がトランザクションを開いていた範囲だけです。

MariaDB のサーバーは種類が `mysql` の接続にも応答しますが、MariaDB 自身のプログラムでダンプされるのは種類が `mariadb` のときだけです。`mysqldump` は、MariaDB にないテーブルを問い合わせてしまいます。


## コントリビュート

Issue とプルリクエストを歓迎します。

PostgreSQL、MySQL、MariaDB、CockroachDB、SQLite、Redis のロゴは各所有者の商標であり、接続を見分けるためにのみ使用しています。[internal/app/logos](internal/app/logos/README.md) を参照してください。

## ライセンス

PixelRow は [MIT License](LICENSE) のもとで公開されています。

---

Co-authored by [Claude Code](https://claude.com/claude-code), with Claude Fable doing the work.
