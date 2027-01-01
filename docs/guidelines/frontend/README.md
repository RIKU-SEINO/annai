# フロントエンドのガイドライン

ブラウザ側（`frontend/`）のコードの書き方を決める。目的は2つある。1つは、拡張機能と埋め込み部品のいずれでも同じcoreが動作すること。もう1つは、利用者の入力と画面の内容を、決めた経路の外に送信しないこと。何を作るかは[設計](../../design/frontend/README.md)で決める。

## 原則

1. **差し替える外部のみを厳密に分離する**：画面の取得、API、DOMの操作、保存先はインターフェースの向こうに置く。ほかはTypeScriptの標準的な書き方にする
2. **coreは実行環境に依存しない**：Chromeの機能や保存先は、coreを実行する側（`apps/`）から渡す
3. **外部から受け取った値は信頼しない**：APIのレスポンス、保存したデータ、LLMが生成した文は、検証してから使い、テキストとして表示する

## 使う技術

| 用途 | 技術 |
|---|---|
| 言語 | TypeScript 6（`strict`） |
| パッケージ管理 | pnpm（workspace） |
| UI | Preact |
| 拡張機能 | WXT |
| APIの型とクライアント | openapi-typescript（TypeSpecから生成したOpenAPIを元に生成する）、openapi-fetch |
| 外部から受け取った値の検証 | Valibot |
| 整形とlint | Biome |
| テスト | Vitest |

## 1つの操作を受け取るまで

「続ける」を例にする。

1. adapter（page-agent）が、入力欄の値とannai自身のUIを除いて画面を取得し、modelの`toSendablePage`が`SendablePage`に変換する
2. model（`RunController`）が、adapter（API）を通して、結果と画面を送信する
3. adapter（API）がレスポンスをValibotで検証し、`Action`として返す
4. modelが状態を更新する。依頼や質問の場合は、uiがその状態を受け取って表示する。annaiが操作する場合は、modelがadapter（DOM）に操作を実行させる
5. modelが、状態を`SessionStore`に保存する

## どの文書を読むか

| 場面 | 文書 |
|---|---|
| 新しい処理を追加する。外部（page-agent、API、ブラウザの機能）を扱う | [structure.md](structure.md) |
| パネルやハイライトを作る | [ui.md](ui.md) |
| エラーを返す。ログを出力する | [errors.md](errors.md) |
| 型、名前、整形とlintを確認する | [style.md](style.md) |
| APIのスキーマを変更する | [api.md](../api.md) |
| テストを書く | [test.md](test.md) |
| 開発環境（コンテナ、コマンドの実行方法）を確認する | [development.md](../development.md) |
| 画面の内容の扱いを確認する | [設計のprivacy.md](../../design/privacy.md) |
