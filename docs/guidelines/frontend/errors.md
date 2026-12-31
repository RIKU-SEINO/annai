# エラーとログ

失敗したときに、利用者には分かる言葉で伝え、開発者には原因を追える手がかりを残す。そのうえで、利用者の画面の内容は出さない。

## 原則

1. **adapterの失敗は値で返す**：APIのエラーや通信の失敗は、adapterから`Outcome`で返す
2. **エラーはadapterでannaiのエラーに変える**：modelとuiは、HTTPやpage-agentを知らない
3. **画面の内容はログに出さない**：利用者の開発者ツールに残る

## 場面ごとのルール

### エラーを返すとき

| ルール | 強さ | 理由 |
|---|---|---|
| adapterのインターフェースは、想定したエラーを`Outcome<T, AnnaiError>`で返す。model、uiの中では普通に`throw`してよい | 必須 | 外部の失敗の扱い忘れを、型で見つける。`Outcome`を使う場所を境界だけにして、書く量を増やしすぎない |
| `AnnaiError`は、`kind`で分かれる判別可能なユニオンにし、modelで定義する（下の表） | 必須 | uiが`kind`だけで表示を選べる |
| adapter（API）は、RFC 9457の`type`を、下の表のとおり`AnnaiError`に変える。`detail`の文言で分岐しない | 必須 | 文言を変えても壊れない（[api.md](../api.md)） |
| `busy`には`Retry-After`の秒数を入れる | 必須 | modelが待つ時間を決められる |
| uiの一番外側に、想定していない誤りを受け止める場所を置き、パネルに「うまく動きませんでした」と出す | 必須 | サイトの画面を壊さない |

| `type`（[設計のapi.mdのエラーの表](../../design/api.md)） | `kind` | modelの扱い |
|---|---|---|
| `run-not-found`、`run-ended` | `not-found` | 案内が終わったと伝え、始め直してもらう |
| `run-conflict`、`request-in-progress` | `conflict` | 同じキーで、間隔を空けて3回まで送り直す。それでも失敗したら、うまく動かなかったと伝える |
| `internal`、`invalid-answer` | `retryable` | 同じキーで、間隔を空けて3回まで送り直す。それでも失敗したら、案内できなかったと伝える |
| `page-too-large`、`request-too-large` | `too-large` | 送り直さず、この画面では案内できないと伝える |
| `limit-exceeded` | `limit` | 利用上限を超えたと伝え、始め直してもらう |
| `busy` | `busy` | `Retry-After`の秒数（なければ決めた秒数）待って、同じキーで送り直す |
| `unavailable` | `unavailable` | 使えないと伝える |
| （通信の失敗） | `network` | 同じキーで、間隔を空けて3回まで送り直す。それでも失敗したら、通信できないと伝える |
| `invalid-request`、`idempotency-key-missing`、`idempotency-key-invalid`、`idempotency-key-reused`、`not-found`、`method-not-allowed`、表にない`type` | — | こちらの誤りなので、`AnnaiError`にせず`throw`する |

### ログを出すとき

| ルール | 強さ | 理由 |
|---|---|---|
| `console`に、画面の内容、目的の文、URL、LLMの返答を出さない | 必須 | 利用者の開発者ツールに残る（[設計のprivacy.md](../../design/privacy.md)） |
| 本番のビルドでは、`console.debug`と`console.log`を消す | 必須 | 調べるための出力を残さない |
| 想定していない誤りは、`console.error`にエラーの種類だけを出す | 推奨 | 画面の内容を出さずに、起きたことは分かる |

## 例

```ts
// model/annai-error.ts

export type AnnaiError =
  | { readonly kind: "not-found" }
  | { readonly kind: "conflict" }
  | { readonly kind: "retryable" }
  | { readonly kind: "too-large" }
  | { readonly kind: "limit" }
  | { readonly kind: "busy"; readonly retryAfterSeconds: number }
  | { readonly kind: "unavailable" }
  | { readonly kind: "network" };

// API の result（前の操作の結果）と名前が重ならないよう、Result ではなく Outcome にする
export type Outcome<T, E = AnnaiError> =
  | { readonly ok: true; readonly value: T }
  | { readonly ok: false; readonly error: E };
```

```ts
// ✗ detail の文言で分岐している
if (problem.detail?.includes("見つかりません")) { ... }
```
