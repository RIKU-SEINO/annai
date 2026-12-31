# 開発環境

手元に入れるものを増やさないため、開発に使うツールはすべてコンテナに入れる。手元に要るのは、DockerとChromeだけ。

## 原則

1. **ツールはコンテナの中で動かす**：Go、Node.js、pnpm、golangci-lintなどを、手元に入れない
2. **バージョンは1か所で決める**：`.devcontainer/Dockerfile`に書き、手元とCIで同じイメージを使う
3. **キーはコンテナの外から渡す**：`backend/.env`に書き、コミットしない

## 構成

| ファイル | 役割 |
|---|---|
| `.devcontainer/Dockerfile` | 開発用のイメージ。Go、Node.js、pnpm、golangci-lintとそのバージョン |
| `compose.yaml` | `workspace`（開発用のコンテナ）と`dynamodb`（DynamoDB Local） |
| `bin/dev` | `workspace`の中でコマンドを動かす。止まっていれば立ち上げる |
| `Makefile` | よく使う操作（立ち上げる、止める、シェルに入る、ビルドし直す）。コードのタスクは、コードを足すときに足す |
| `.devcontainer/devcontainer.json` | エディタから`workspace`につなぐときの設定。使わなくてもよい |

| 置き場所 | 内容 |
|---|---|
| リポジトリ | `workspace`の`/workspace`にバインドマウントする。コンテナで作ったファイルも、手元のユーザーの持ち物になる |
| Goのモジュールとビルドのキャッシュ、pnpmのストア | 名前付きボリュームに置く。コンテナを作り直しても残る |

## 使い方

```sh
make                    # タスクの一覧を出す
make up                 # 立ち上げる
make sh                 # workspace のシェルに入る
bin/dev go version      # workspace の中で1つのコマンドを動かす
make build              # Dockerfile を変えたとき、ビルドし直して立ち上げる
make fe-check           # フロントエンドの lint、型、テストを回す
make down               # 止めて消す
make clean              # 止めて、キャッシュのボリュームも消す
```

よく使う操作は`Makefile`にまとめ、手元の`make`で動かす。`make`はmacOSに最初から入っているので、手元の依存は増えない。

| 使うもの | 場所 |
|---|---|
| annai API | 手元の`http://localhost:8080`（`workspace`の8080番） |
| 拡張機能の開発用サーバー（WXT）、確かめるためのページ | 手元の`localhost:3000`（`workspace`の3000番）。どちらか一方だけを動かす |
| DynamoDB Local | `workspace`の中から`$DYNAMODB_ENDPOINT`。メモリにだけ置き、止めると消える |

## 手元のChromeで確かめる

LLMのキーなしで、拡張機能とannai APIをつないで確かめる。`LLM_PROVIDER=stub`のAPIは、画面の最初の要素を3回押させてから`finish`を返す。

1. annai APIを動かす：`bin/dev sh -c 'cd backend && go run ./cmd/localdb && LLM_PROVIDER=stub go run ./cmd/api'`
2. 確かめるためのページを配る：`bin/dev sh -c 'cd frontend/apps/extension && pnpm dev-pages'`
3. 拡張機能をビルドする：`bin/dev sh -c 'cd frontend/apps/extension && pnpm build'`。APIのURLを変えるときは`WXT_API_BASE_URL`を渡す
4. Chromeの`chrome://extensions`でデベロッパーモードを有効にし、「パッケージ化されていない拡張機能を読み込む」で`frontend/apps/extension/.output/chrome-mv3`を選ぶ
5. `http://localhost:3000/`を開き、ツールバーのannaiのボタンを押す。オリジンの権限を求められたら許可する

APIへの通信は背景のスクリプトから送るので、`CORS_ALLOWED_ORIGINS`に拡張機能のオリジンを足さなくてよい。ビルドし直したら、`chrome://extensions`で再読み込みする。

## 場面ごとのルール

| ルール | 強さ | 理由 |
|---|---|---|
| コマンドは`bin/dev`を通して動かす。手元に`go`や`pnpm`を入れて動かさない | 必須 | 手元とコンテナで、バージョンが食い違わないようにする |
| ツールを足すときや、バージョンを上げるときは、`.devcontainer/Dockerfile`を直す | 必須 | バージョンを1か所で決める |
| 外から取ってくるバイナリは、公開されているチェックサムで確かめてから入れる | 必須 | 取ってくる途中で差し替えられたものを入れない |
| LLMとLangfuseのキーは`backend/.env`に書く。`backend/.env.example`には名前だけを書く | 必須 | キーをコミットしない（[backend/config.md](backend/config.md)） |
| ポートは`127.0.0.1`にだけ出す | 必須 | 同じネットワークのほかの機器から、手元のAPIを呼べないようにする |
