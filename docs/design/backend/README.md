# サーバー側（annai API）

Runごとに操作の履歴を持ち、LLMに次の操作を決めさせ、検証してから返す。コードの書き方は[ガイドライン](../../guidelines/backend/README.md)に書く。

## 要点

1. **Runごとに履歴を持ち、毎回LLMに渡す**：同じ所を回らず、行き止まりから戻れるようにする
2. **LLMの返答は、検証してから返す**：画面にない要素を指す操作は返さない
3. **Runの間だけ保存する**：終わったら期限で消す

## 1つのリクエストの流れ

断るべきリクエストはLLMを呼ぶ前に返す。ロックを取ってから処理し、成功した返答だけを保存する（ロックは[api.md](../api.md)の再送）。図は「続ける」のときで、「始める」はRunを読まずに作る。

```mermaid
---
config:
  theme: redux-color
  layout: elk
  themeCSS: '.actor { fill: #FFFFFF !important; stroke: #28253D !important; stroke-width: 2px !important; } .messageLine1 { stroke: #999999 !important; }'
---
%% 目的: 断るべきリクエストはLLMの前で返し、ロックを取ってから処理して、成功した返答だけを保存することを示す
%% 読み手: annaiのバックエンドを書く人
sequenceDiagram
  participant C as クライアント
  box rgb(255,247,237) annai API
    participant M as middleware
    participant H as handler
    participant U as usecase
  end
  box rgb(240,249,255) DynamoDB
    participant DI@{ "type": "database", "alias": "idempotencyのテーブル" }
    participant DR@{ "type": "database", "alias": "runsのテーブル" }
  end
  box rgb(245,243,255) 外部のサービス
    participant L as LLM
  end
  C->>M: POST /runs/{run_id}/steps（Idempotency-Key、結果、画面）
  Note over M: ログ、panicの回復、CORS、本文の上限、全体の時間の上限
  Note over M: Idempotency-Keyがない → 400（idempotency-key-missing）<br/>UUIDの形でない → 400（idempotency-key-invalid）<br/>本文が上限を超えた → 413（request-too-large）
  M->>DI: ロックを取る（キー、本文のハッシュ、トークン）
  DI-->>M: キーの記録
  Note over M: 返答が保存済み → 保存した返答を返す<br/>処理中 → 409（request-in-progress）<br/>本文が違う → 422（idempotency-key-reused）
  M->>H: リクエスト
  Note over H: 入力がルールに合わない → 400（invalid-request）<br/>画面の内容が上限を超えた → 413（page-too-large）
  H->>U: ContinueRun
  U->>DR: Runを読む
  Note over U: Runが見つからない → 404（run-not-found）<br/>終わったRunを続けようとした → 409（run-ended）<br/>手順が30を超えた → 429（limit-exceeded）
  U->>L: 次の操作を問い合わせる
  L-->>U: 操作とメモ
  Note over U: LLMの返答がルールに合わない → 502（invalid-answer）<br/>LLMが混んでいる、つながらない → 503（busy）
  U->>DR: Runを保存する
  Note over U: 同じRunが同時に更新された → 409（run-conflict）
  U->>H: 次の操作
  H->>M: 200
  M->>DI: 返答を保存し、ロックを外す
  M->>C: 200（次の操作）
  rect rgb(253,226,226)
    Note over M,DI: 途中で失敗したとき
    M->>DI: ロックを外す（返答は保存しない）
    M->>C: 4xxか5xx（problem+json）
  end
```

## 履歴

`run_id`ごとに、これまでの操作の履歴（どの画面で何をしたか）を持ち、毎回LLMに渡す。

Runは、操作が返るたびに続き、`finish`か`unable`で終わる。どちらでも、最後の更新から1時間で期限（TTL）により削除される。

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: Runは操作が返るたびに続き、finishかunableで終わり、どちらでも最後の更新から1時間で削除されることを示す
%% 読み手: annaiの開発者
stateDiagram-v2
  direction LR
  続く: 続いている（次の結果を待つ）
  終わり: 終了した
  削除: 削除された（TTL）
  [*] --> 続く: POST /runs
  続く --> 続く: POST steps → click、input、back、request、ask
  続く --> 終わり: POST steps → finishかunable
  終わり --> 終わり: POST steps → 409（run-ended）
  続く --> 削除: 最後の更新から1時間
  終わり --> 削除: 最後の更新から1時間
  削除 --> [*]
  note right of 続く: 手順が30を超えた → 429（limit-exceeded）
  note right of 削除: POST steps → 404（run-not-found）
```

| 点 | 内容 |
|---|---|
| 中身 | 手順ごとに残す（下の表）。画面の構造は残さない |
| 手順の数 | 1つのRunで30まで。超えたら429を返す。1つの項目の上限（400KB）に収め、LLMのコストに歯止めをかける |
| 保存先 | DynamoDB。1つのRunを1つの項目にする |
| 消す時期 | 最後の更新から1時間で、期限（TTL）で消す。更新のたびに延ばす。1つの目的は数分から数十分で終わり、途中で少し席を外しても続けられる長さにする |
| 同時の更新 | バージョンを使った条件付き書き込みで、同時に届いた更新の取りこぼしを防ぐ |
| 再送 | `Idempotency-Key`ごとに返答を保存し、同じリクエストには保存した返答を返す（[api.md](../api.md)の再送） |

手順ごとに残すものと、LLMに渡すもの：

| 項目 | 手順に残す | LLMに渡す |
|---|---|---|
| 画面のURL | 残す | 渡さない |
| 画面の題 | 残す | 渡す |
| 読み取り方（`format`） | 残す | 渡さない |
| 決めた操作（種類、入力する内容） | 残す | 渡す |
| 押した要素の文言（100文字まで） | 残す | 渡す |
| 頼んだことと質問（`request`と`ask`の`message`） | 残す（操作の一部） | 渡す |
| LLMのメモ（`note`） | 残す | 渡す |
| 利用者の答え（`answer`） | 残す | 渡す |
| 結果（`result`） | 残す | 渡す |
| モデル、effort、プロンプトのバージョン、トークン数、時間 | 残す | 渡さない |

LLMには、これに加えて、目的と、いまの画面の題と構造を渡す。

## 返答の確認

LLMの返答は、次を検証してから返す。

- `type`が7つの操作（[api.md](../api.md)の`action`）のどれかである
- 操作の種類と、番号（`target`）の有無が合っている。`click`と`input`には番号があり、`request`は示せる要素があるときだけ番号を持ち、ほかにはない
- `target`が、送られてきた画面の中にある
- 種類ごとに入る項目だけが入っている（`label`は`click`、`input`、`request`だけ、`value`は`input`だけ、`options`は`ask`だけで2〜4つ）
- 長さが上限（[api.md](../api.md)の長さの上限）に収まっている

## サービスの分け方

annai APIとLLM Gatewayは1つのサービスにし、LLM Gatewayの役割を、API の中のLLMの呼び出しの部分に持たせる。境界を守っておけば、後で別のサービスに切り出せる（守り方は[ガイドラインのstructure.md](../../guidelines/backend/structure.md)）。

| 切り出す目安 | 切り出すときの形 |
|---|---|
| LLMを使うサービスが2つ以上になった | LLMの呼び出しの部分を、別のサービス（LLM Gateway）に移す |
| キーやコストの上限を、1か所でまとめて管理したくなった | annai APIの側には、HTTPでLLM Gatewayを呼ぶ実装を置く。処理の流れは変わらない |
| LLMの呼び出しだけを、別に増やす必要が出た | 同上 |

## 未決事項

- **LLMの返答が確認を通らなかったときに、リトライするか、分からないと伝えるか**：決まるまでは、サーバーはリトライせず502（`invalid-answer`）を返し、クライアントが同じキーで送り直す。スキーマに合わずに止まったとき（`schema_enforcement_failed`）だけは、サーバーが1回リトライする（[llm.md](llm.md)）
- **認証と利用枠**：利用者をどう見分けるか、1人あたりの上限（回数かコストか）をどう決めるか。決まるまでは、1人の使いすぎでLLMのコストが膨らむのを防げない
