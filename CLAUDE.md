# annai

初めて使うWebサイトでも目的を達成できるように、画面の上で操作を支援するサービス。
目的は`docs/project/`、設計は`docs/design/`、コードの規約は`docs/guidelines/`に置く（索引は`docs/README.md`）。

## ルール

- 返答とドキュメントは日本語で書く。書き方は`docs/guidelines/writing.md`に従う
- 設計を変えるときや判断に迷うときは、選択肢とおすすめを提示して確認する
- `docs/`の内容は暫定。従う前提で使うが、合わない場面や矛盾に気づいたら、進める前に指摘する
- LLMのAPIキーはサーバー側でだけ読み込む。ブラウザで動くコードに書かず、コミットもしない
- 開発ツールはホストにインストールしない。コマンドは`bin/dev`経由で、開発用コンテナの中で実行する（`docs/guidelines/development.md`）

## 注意

- page-agentの出力には、入力欄の初期値や編集中のテキストが含まれる。LLMに送信する前に除去する（`docs/design/frontend/page-agent.md`）
