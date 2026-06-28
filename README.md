# none-perf-go

N+1問題（`follows`への範囲SELECT + `users`への主キーSELECTをN回）と、JOINによる単一クエリの性能差を実測するための検証用Webアプリ。PostgreSQLを使用する。

## テーブル

- `users (id, name, created_at, updated_at)`
- `follows (id, followee_user_id, follower_user_id, created_at, updated_at)`

`follows.followee_user_id` にインデックスを張ってあるので、両エンドポイントとも「フルスキャンのせいで遅い」わけではなく、クエリ回数の差だけが性能差に現れるようになっている。

## 接続先の設定（環境変数）

すべてのコマンド（`dbsetup` / `seed` / `server`）が共通で読む。libpq標準の環境変数名を使うため、`psql`での動作確認時にもそのまま使い回せる。

| 変数 | 既定値 |
|---|---|
| `PGHOST` | `127.0.0.1` |
| `PGPORT` | `5432` |
| `PGUSER` | `postgres` |
| `PGPASSWORD` | `postgres` |
| `PGDATABASE` | `none_perf` |
| `PGSSLMODE` | `disable` |
| `DB_MAX_OPEN_CONNS` | `20` |

`DB_MAX_OPEN_CONNS`は`cmd/server`のみが使う（`database/sql`コネクションプールの`MaxOpenConns`/`MaxIdleConns`に同値で設定される）。負荷テストの同時実行数(`-c`等)に応じて調整する。

例: 別のホストに向ける場合

```bash
export PGHOST=db.example.com PGPORT=5432 PGUSER=app PGPASSWORD=secret PGDATABASE=none_perf
```

## 使い方

### 1. DB・テーブルの作成（`cmd/dbsetup`）

対象データベースが無ければ作成し、`users`・`follows`テーブルとインデックスを作り直す（既存のテーブルがあれば`DROP`して再作成するため、毎回データがリセットされる点に注意）。データベース自体が既に存在する場合はそれは壊さない。

```bash
go run ./cmd/dbsetup
```

### 2. 初期データ投入（`cmd/seed`）

ユーザーをN件、各ユーザーに対してM件のフォロワー（既存ユーザーからランダム選択、自己フォロー・重複の排除はしない）を投入する。`dbsetup`実行直後（テーブルが空でidが1から振り直された状態）に実行することを前提にしている。

```bash
go run ./cmd/seed -users=1000 -followers-per-user=20
```

| フラグ | 意味 | 必須 |
|---|---|---|
| `-users` | 作成するユーザー数 N（1以上） | 必須 |
| `-followers-per-user` | ユーザー1人あたりのフォロワー数 M（0以上） | 必須 |

大量データでもメモリに溜め込まず`COPY`でストリーミング投入するので、N・Mを大きくしても安全（例: `-users=20000 -followers-per-user=50` で`follows`約100万行）。

### 3. サーバー起動（`cmd/server`）

```bash
go run ./cmd/server
```

- リスンポートは環境変数 `PORT`（既定 `8080`）。
- 起動時に3本のSQLを`Prepare`し、リクエストごとに同じPrepared Statementを再利用する。
- DBコネクションプールは`DB_MAX_OPEN_CONNS`(既定20)で`MaxOpenConns`/`MaxIdleConns`を同値に設定している。同時実行数がこれを超えると、新規リクエストはプールに空きができるまで待たされる（Goのgoroutineスケジューラ自体は1リクエストのDB待ちが他リクエストを止める原因にはならないが、プールサイズが小さすぎるとここで滞りが発生する）。`/simple`はリクエスト1件あたりN回のクエリを逐次実行するため、`/joined`よりずっと少ない同時実行数でこのプール待ちに到達しやすい。
- 各DBクエリには5秒のタイムアウトを設定している（Postgres側のハングでコネクションが無期限に専有されるのを防ぐための安全弁）。

#### `GET /simple?range=X` — N+1パターン

`follows`への1回のSELECT（対象followee_user_idは`[1, X]`からランダムに選択）に続けて、取得したフォロワーIDの数だけ`users`への主キーSELECTを1件ずつ発行する（1+N回）。

```bash
curl 'http://localhost:8080/simple?range=100'
```

#### `GET /joined?range=X` — JOINパターン

```sql
SELECT u.id, u.name
FROM follows f
JOIN users u ON u.id = f.follower_user_id
WHERE f.followee_user_id = ?
```

を1回発行するだけ。

```bash
curl 'http://localhost:8080/joined?range=100'
```

#### レスポンス形式（両エンドポイント共通）

```json
{"followers": [{"id": 1, "name": "user_1"}, {"id": 2, "name": "user_2"}]}
```

対象となる`followee_user_id`は`[1, X]`の範囲でランダムに選ばれるだけで、実在チェックは行わない。該当フォロワーが0件の場合は`{"followers": []}`を返す（エラーではない）。

`range`が無い・整数でない・0以下の場合は `400 Bad Request` + `{"error": "..."}` を返す。

## 性能比較の例

```bash
go run ./cmd/dbsetup
go run ./cmd/seed -users=20000 -followers-per-user=50
go run ./cmd/server &

for i in $(seq 1 20); do curl -s -o /dev/null -w '%{time_total}\n' 'http://localhost:8080/simple?range=20000'; done
for i in $(seq 1 20); do curl -s -o /dev/null -w '%{time_total}\n' 'http://localhost:8080/joined?range=20000'; done
```

同時実行下での比較（コネクションプールの圧迫具合の違いも見える）:

```bash
seq 1 50 | xargs -P 50 -I{} curl -s -o /dev/null -w '%{time_total}\n' 'http://localhost:8080/simple?range=20000'
seq 1 50 | xargs -P 50 -I{} curl -s -o /dev/null -w '%{time_total}\n' 'http://localhost:8080/joined?range=20000'
```
