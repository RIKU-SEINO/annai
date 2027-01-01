# annai

初めて使うWebサイトでも目的を達成できるように、画面の上で手伝うサービス。
目的は`docs/project/`、設計は`docs/design/`、コードの書き方は`docs/guidelines/`（案内は`docs/README.md`）。

## 決まり

- 返答とドキュメントは日本語
- 設計を変えるときや迷ったときは、選択肢とおすすめを出して聞く
- docs/に書いてあることは仮置き。従う前提で使うが、合わない場面や食い違いに気づいたら、そのまま進めずに指摘する
- LLMのキーはサーバー側だけで読む。ブラウザで動くコードに書かず、コミットもしない
- 開発のツールは手元に入れない。コマンドは`bin/dev`を通して、開発用のコンテナの中で動かす（`docs/guidelines/development.md`）

## 注意

- page-agentの出力には、入力欄の初期値や編集中の文章が混ざる。LLMに送る前に除く（`docs/design/frontend/page-agent.md`）
