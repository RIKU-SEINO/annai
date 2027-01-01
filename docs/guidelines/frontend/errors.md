# エラーとログ

失敗したときに、利用者には理解できる言葉で伝え、開発者には原因を追跡できる手がかりを残す。そのうえで、利用者の画面の内容は出力しない。

## 原則

1. **adapterの失敗は値で返す**：APIのエラーや通信の失敗は、adapterから`Outcome`で返す
2. **エラーはadapterでannaiのエラーに変換する**：modelとuiは、HTTPやpage-agentに依存しない
3. **画面の内容はログに出力しない**：ログは利用者の開発者ツールに残る

## 場面ごとのルール

### エラーを返すとき

| ルール | 強さ | 理由 |
|---|---|---|
| adapterのインターフェースは、想定したエラーを`Outcome<T, AnnaiError>`で返す。model、uiの中では通常どおり`throw`してよい | 必須 | 外部の失敗の処理漏れを、型で検出する。`Outcome`を使う箇所を境界に限定して、コードの量を増やしすぎない |
| `AnnaiError`は、`kind`で判別するユニオン型にし、modelで定義する（下の表） | 必須 | uiが`kind`のみで表示を選択できる |
| adapter（API）は、RFC 9457の`type`を、下の表のとおり`AnnaiError`に変換する。`detail`の文言で分岐しない | 必須 | 文言を変更しても、分岐が壊れない（[api.md](../api.md)） |
| `busy`には`Retry-After`の秒数を格納する | 必須 | modelが待機時間を決められる |
| uiの最も外側に、想定していないエラーを捕捉するエラーバウンダリを置き、パネルに「うまく動きませんでした」と表示する | 必須 | サイトの画面を壊さない |

| `type`（[設計のapi.mdのエラーの表](../../design/api.md)） | `kind` | modelの扱い |
|---|---|---|
| `run-not-found`、`run-ended` | `not-found` | 案内が終了したことを伝え、利用者に再開始を促す |
| `run-conflict`、`request-in-progress` | `conflict` | 同じキーで、間隔を空けて3回まで再送する。それでも失敗した場合は、処理に失敗したことを伝える |
| `internal`、`invalid-answer` | `retryable` | 同じキーで、間隔を空けて3回まで再送する。それでも失敗した場合は、案内できなかったことを伝える |
| `page-too-large`、`request-too-large` | `too-large` | 再送せず、この画面では案内できないことを伝える |
| `limit-exceeded` | `limit` | 利用上限を超えたことを伝え、利用者に再開始を促す |
| `busy` | `busy` | `Retry-After`の秒数（ない場合は既定の秒数）待機して、同じキーで再送する |
| `unavailable` | `unavailable` | 利用できないことを伝える |
| （通信の失敗） | `network` | 同じキーで、間隔を空けて3回まで再送する。それでも失敗した場合は、通信できないことを伝える |
| `invalid-request`、`idempotency-key-missing`、`idempotency-key-invalid`、`idempotency-key-reused`、`not-found`、`method-not-allowed`、表にない`type` | — | annai側の誤りのため、`AnnaiError`にせず`throw`する |

### ログを出力するとき

| ルール | 強さ | 理由 |
|---|---|---|
| `console`に、画面の内容、目的の文、URL、LLMの返答を出力しない | 必須 | ログは利用者の開発者ツールに残る（[設計のprivacy.md](../../design/privacy.md)） |
| 本番のビルドでは、`console.debug`と`console.log`を削除する | 必須 | 調査用の出力を残さない |
| 想定していないエラーは、`console.error`にエラーの種類のみを出力する | 推奨 | 画面の内容を出力せずに、何が起きたかを把握できる |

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

// API の result（前の操作の結果）と名前が重複しないよう、Result ではなく Outcome にする
export type Outcome<T, E = AnnaiError> =
  | { readonly ok: true; readonly value: T }
  | { readonly ok: false; readonly error: E };
```

```ts
// ✗ detail の文言で分岐している
if (problem.detail?.includes("見つかりません")) { ... }
```
