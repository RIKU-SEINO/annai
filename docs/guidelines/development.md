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
| `compose.yaml` | `workspace`（開発用のコンテナ）と`dynamodb`（DynamoDB Local）。本番に載せるAPIのイメージは、別のサービス（`api`）として作る |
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
make down               # 止めて消す
make clean              # 止めて、キャッシュのボリュームも消す
```

よく使う操作は`Makefile`にまとめ、手元の`make`で動かす。`make`はmacOSに最初から入っているので、手元の依存は増えない。

| 使うもの | 場所 |
|---|---|
| annai API | 手元の`http://localhost:8080`（`workspace`の8080番） |
| 拡張機能の開発用サーバー（WXT） | 手元の`localhost:3000`（`workspace`の3000番） |
| DynamoDB Local | `workspace`の中から`$DYNAMODB_ENDPOINT`。メモリにだけ置き、止めると消える |

## 場面ごとのルール

| ルール | 強さ | 理由 |
|---|---|---|
| コマンドは`bin/dev`を通して動かす。手元に`go`や`pnpm`を入れて動かさない | 必須 | 手元とコンテナで、バージョンが食い違わないようにする |
| ツールを足すときや、バージョンを上げるときは、`.devcontainer/Dockerfile`を直す | 必須 | バージョンを1か所で決める |
| 外から取ってくるバイナリは、公開されているチェックサムで確かめてから入れる | 必須 | 取ってくる途中で差し替えられたものを入れない |
| LLMとLangfuseのキーは`backend/.env`に書く。`backend/.env.example`には名前だけを書く | 必須 | キーをコミットしない（[backend/config.md](backend/config.md)） |
| ポートは`127.0.0.1`にだけ出す | 必須 | 同じネットワークのほかの機器から、手元のAPIを呼べないようにする |
