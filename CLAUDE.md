# annai

初めて使うWebサイトであっても目的を達成できるように、画面の上で操作を支援するサービス。
目的は`docs/project/`、設計は`docs/design/`、規約は`docs/guidelines/`に置く。索引と、文書を読むときの前提は`docs/README.md`に書く。

## ルール

- ドキュメント、コメント、プロンプトは日本語で書き、`docs/guidelines/writing.md`に従う
- LLMのAPIキーはサーバー側でのみ読み込む。ブラウザで動くコードに書かず、コミットもしない（`docs/guidelines/backend/config.md`）
- 開発ツールはホストにインストールしない。コマンドは`bin/dev`経由で、開発用コンテナの中で実行する（`docs/guidelines/development.md`）
- page-agentの出力には、入力欄の初期値や編集中のテキストが含まれる。LLMに送信する前に除去する（`docs/design/frontend/page-agent.md`）
