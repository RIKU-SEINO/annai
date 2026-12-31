# フロントエンドのガイドライン

ブラウザ側（`frontend/`）のコードの書き方を決める。目的は2つある。拡張機能でも埋め込み部品でも同じcoreが動くこと。利用者の入力と画面の内容を、決めた経路の外に出さないこと。何を作るかは[設計](../../design/frontend/README.md)で決める。

## 原則

1. **差し替える外部だけを厳しく分ける**：画面の読み取り、API、DOMの操作、保存先はインターフェースの向こうに置く。ほかはTypeScriptの普通の書き方にする
2. **coreはどこで動くかを知らない**：Chromeの機能や保存先は、動かす側（`apps/`）から渡す
3. **外から来た値は信じない**：APIの返答、保存したデータ、LLMが書いた文は、検証してから使い、文字として表示する

## 使う技術

| 用途 | 技術 |
|---|---|
| 言語 | TypeScript 6（`strict`） |
| パッケージの管理 | pnpm（workspace） |
| UI | Preact |
| 拡張機能 | WXT |
| APIの型とクライアント | openapi-typescript（TypeSpecから生成したOpenAPIから作る）、openapi-fetch |
| 外から来た値の検証 | Valibot |
| 整形とlint | Biome |
| テスト | Vitest |

## 1つの操作が返るまで

「続ける」を例にする。

1. adapter（page-agent）が、入力欄の値とannai自身のUIを除いて画面を読み取り、modelの`toSendablePage`が`SendablePage`にする
2. model（`RunController`）が、adapter（API）を通して、結果と画面を送る
3. adapter（API）が返答をValibotで検証し、`Action`として返す
4. modelが状態を変える。案内なら、uiがその状態を受け取って表示する。代行なら、modelがadapter（DOM）に実行させる
5. modelが、状態を`SessionStore`に保存する

## どの文書を読むか

| 場面 | 文書 |
|---|---|
| 新しい処理を足す。外部（page-agent、API、ブラウザの機能）を扱う | [structure.md](structure.md) |
| パネルやハイライトを作る | [ui.md](ui.md) |
| エラーを返す。ログを出す | [errors.md](errors.md) |
| 型、名前、整形とlint | [style.md](style.md) |
| APIの形を変える | [api.md](../api.md) |
| テストを書く | [test.md](test.md) |
| 開発環境（コンテナ、コマンドの動かし方） | [development.md](../development.md) |
| 画面の内容の扱いを確認する | [設計のprivacy.md](../../design/privacy.md) |
