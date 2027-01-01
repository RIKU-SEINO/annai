# 開発環境

ホストにインストールするものを増やさないため、開発に使うツールはすべてコンテナにインストールする。ホストに必要なものは、DockerとChromeのみにする。

## 原則

1. **ツールはコンテナの中で実行する**：Go、Node.js、pnpm、golangci-lintなどを、ホストにインストールしない
2. **バージョンは1か所で決める**：`.devcontainer/Dockerfile`に書き、ホストとCIで同じイメージを使う
3. **キーはコンテナの外から渡す**：`backend/.env`に書き、コミットしない

## 構成

| ファイル | 役割 |
|---|---|
| `.devcontainer/Dockerfile` | 開発用のイメージを定義する。Go、Node.js、pnpm、golangci-lintとそのバージョンを含む |
| `compose.yaml` | `workspace`（開発用のコンテナ）と`dynamodb`（DynamoDB Local）を定義する |
| `bin/dev` | `workspace`の中でコマンドを実行する。コンテナが停止していれば起動する |
| `Makefile` | よく使う操作（起動、停止、シェルへの接続、再ビルド）を定義する。コードのタスクは、コードを追加するときに追加する |
| `.devcontainer/devcontainer.json` | エディタから`workspace`に接続するときの設定を定義する。使わなくてもよい |

| 配置先 | 内容 |
|---|---|
| リポジトリ | `workspace`の`/workspace`にバインドマウントする。コンテナで作成したファイルも、ホストのユーザーが所有する |
| Goのモジュールとビルドのキャッシュ、pnpmのストア | 名前付きボリュームに置く。コンテナを再作成しても残る |

## 使い方

```sh
make                    # タスクの一覧を表示する
make up                 # 起動する
make sh                 # workspace のシェルに接続する
bin/dev go version      # workspace の中で1つのコマンドを実行する
make build              # Dockerfile を変更したとき、再ビルドして起動する
make fe-check           # フロントエンドの lint、型検査、テストを実行する
make down               # 停止して削除する
make clean              # 停止して、キャッシュのボリュームも削除する
```

よく使う操作は`Makefile`にまとめ、ホストの`make`で実行する。`make`はmacOSに標準でインストールされているため、ホストの依存は増えない。

| 対象 | アクセス先 |
|---|---|
| annai API | ホストの`http://localhost:8080`（`workspace`の8080番） |
| 拡張機能の開発用サーバー（WXT）、動作確認用のページ | ホストの`localhost:3000`（`workspace`の3000番）。どちらか一方のみを起動する |
| DynamoDB Local | `workspace`の中から`$DYNAMODB_ENDPOINT`でアクセスする。データはメモリにのみ置き、停止すると消える |

## ホストのChromeで動作を確認する

LLMのキーなしで、拡張機能とannai APIを接続して動作を確認する。`LLM_PROVIDER=stub`のAPIは、画面の最初の要素を3回クリックさせてから`finish`を返す。

1. annai APIを起動する：`bin/dev sh -c 'cd backend && go run ./cmd/localdb && LLM_PROVIDER=stub go run ./cmd/api'`
2. 動作確認用のページを配信する：`bin/dev sh -c 'cd frontend/apps/extension && pnpm dev-pages'`
3. 拡張機能をビルドする：`bin/dev sh -c 'cd frontend/apps/extension && pnpm build'`。APIのURLを変更するときは`WXT_API_BASE_URL`を渡す
4. Chromeの`chrome://extensions`でデベロッパーモードを有効にし、「パッケージ化されていない拡張機能を読み込む」で`frontend/apps/extension/.output/chrome-mv3`を選択する
5. `http://localhost:3000/`を開き、ツールバーのannaiのボタンをクリックする。オリジンの権限を求められた場合は許可する

APIへのリクエストはバックグラウンドスクリプトから送信するため、`CORS_ALLOWED_ORIGINS`に拡張機能のオリジンを追加しなくてよい。再ビルドした後は、`chrome://extensions`で再読み込みする。

## 場面ごとのルール

| ルール | 強さ | 理由 |
|---|---|---|
| コマンドは`bin/dev`を通して実行する。ホストに`go`や`pnpm`をインストールして実行しない | 必須 | ホストとコンテナで、バージョンが食い違わないようにする |
| ツールを追加するときや、バージョンを上げるときは、`.devcontainer/Dockerfile`を変更する | 必須 | バージョンを1か所で決める |
| 外部からダウンロードするバイナリは、公開されているチェックサムで検証してからインストールする | 必須 | ダウンロードの途中で改ざんされたものをインストールしない |
| LLMとLangfuseのキーは`backend/.env`に書く。`backend/.env.example`には名前のみを書く | 必須 | キーをコミットしない（[backend/config.md](backend/config.md)） |
| ポートは`127.0.0.1`にのみ公開する | 必須 | 同じネットワークのほかの機器から、ホストのAPIを呼び出せないようにする |
