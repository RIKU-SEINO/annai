# サーバー側（annai API）

Runごとに操作の履歴を保持し、LLMに次の操作を判断させ、検証してから返す。コードの書き方は[ガイドライン](../../guidelines/backend/README.md)に書く。

## 要点

1. **Runごとに履歴を保持し、毎回LLMに渡す**：同じ操作を繰り返すループを防ぎ、目的と関係ないページから戻れるようにする
2. **LLMの返答は、検証してから返す**：画面にない要素を指す操作は返さない
3. **Runの間のみ保存する**：終了した後、有効期限で削除する

## 1つのリクエストの流れ

拒否するリクエストは、LLMを呼び出す前にエラーを返す。ロックを取得してから処理し、成功した返答のみを保存する（ロックは[api.md](../api.md)の再送）。図は「Runを続ける」の場合を示す。「Runを開始する」では、Runを読み込まずに作成する。

```mermaid
---
config:
  theme: redux-color
  layout: elk
  themeCSS: '.actor { fill: #FFFFFF !important; stroke: #28253D !important; stroke-width: 2px !important; } .messageLine1 { stroke: #999999 !important; }'
---
%% 目的: 拒否するリクエストはLLMの呼び出しの前にエラーを返し、ロックを取得してから処理して、成功した返答のみを保存することを示す
%% 読み手: annaiのバックエンドの開発者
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
  M->>DI: ロックを取得する（キー、本文のハッシュ、トークン）
  DI-->>M: キーの記録
  Note over M: 返答が保存済み → 保存した返答を返す<br/>処理中 → 409（request-in-progress）<br/>本文が異なる → 422（idempotency-key-reused）
  M->>H: リクエスト
  Note over H: 入力がルールに合わない → 400（invalid-request）<br/>画面の内容が上限を超えた → 413（page-too-large）
  H->>U: ContinueRun
  U->>DR: Runを読み込む
  Note over U: Runが見つからない → 404（run-not-found）<br/>終了したRunを続けようとした → 409（run-ended）<br/>ステップが30を超えた → 429（limit-exceeded）
  U->>L: 次の操作を問い合わせる
  L-->>U: 操作とメモ
  Note over U: LLMの返答がルールに合わない → 502（invalid-answer）<br/>LLMが混雑しているか、接続できない → 503（busy）
  U->>DR: Runを保存する
  Note over U: 同じRunが同時に更新された → 409（run-conflict）
  U->>H: 次の操作
  H->>M: 200
  M->>DI: 返答を保存し、ロックを解放する
  M->>C: 200（次の操作）
  rect rgb(253,226,226)
    Note over M,DI: 途中で失敗したとき
    M->>DI: ロックを解放する（返答は保存しない）
    M->>C: 4xxか5xx（problem+json）
  end
```

## 履歴

`run_id`ごとに、それまでの目的と操作の履歴（どの目的で、どの画面で、どの操作を実行したか）を保持し、毎回LLMに渡す。

Runは、利用者が同じタブで「最初からやり直す」を押すまで続く、1つ以上の目的のやり取りを指す。`finish`か`unable`で目的の結果を返した後も終了せず、次の目的を待つ。最後の更新から1時間で、有効期限（TTL）により削除される。

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: Runは結果を返した後も次の目的を待って続き、最後の更新から1時間で削除されることを示す
%% 読み手: annaiの開発者
stateDiagram-v2
  direction LR
  進行: 目的を進めている（次の結果を待つ）
  待機: 次の目的を待つ
  削除: 削除された（TTL）
  [*] --> 進行: POST /runs
  進行 --> 進行: POST steps → click、input、back、request、ask
  進行 --> 待機: POST steps → finishかunable
  待機 --> 進行: 次の目的を受け取る
  進行 --> 削除: 最後の更新から1時間
  待機 --> 削除: 最後の更新から1時間
  削除 --> [*]
  note right of 進行: 1つの目的のステップが30を超えたか、Runのステップが99を超えた → 429（limit-exceeded）
  note right of 削除: POST steps → 404（run-not-found）
```

| 項目 | 内容 |
|---|---|
| 保存する内容 | ステップごとに保存する（下の表）。画面の構造は保存しない |
| ステップの数 | 1つの目的で30まで、1つのRunで99までにする。超えた場合は429を返す。目的ごとの上限は、LLMが同じ操作を繰り返し続けることを防ぐ。Runの上限は、下の「保存先」のトランザクションで一度に書き込める項目の数（100）に収めるためである |
| 保存先 | DynamoDBに保存する。Runの情報（ID、バージョン、有効期限）をrunsテーブルの1つの項目に、ステップを1つずつstepsテーブルの項目（キーは`run_id`とステップの番号）に保存する。1つの項目の上限（400KB）に、Runのステップの数が影響しないようにするためである |
| 有効期限 | 最後の更新から1時間で、有効期限（TTL）により削除する。更新のたびに延長する。Runを更新するたびに、同じトランザクションで、すべてのステップの有効期限をRunと同じ時刻に書き直す。ステップの有効期限がRunと常に一致し、一部のみが先に削除されることがないようにするためである。ステップの有効期限は削除のためのみに使い、読み込むときの判定にはRunの有効期限を使う |
| 同時の更新 | バージョンを使った条件付き書き込みで、同時に受信した更新の消失を防ぐ |
| 再送 | `Idempotency-Key`ごとに返答を保存し、同じリクエストには保存した返答を返す（[api.md](../api.md)の再送） |

ステップごとに保存するデータと、LLMに渡すデータ：

| 項目 | ステップに保存する | LLMに渡す |
|---|---|---|
| 画面のURL | 保存する | 渡さない |
| 画面のタイトル | 保存する | 渡す |
| 取得形式（`format`） | 保存する | 渡さない |
| 判断した操作（種類、入力する値） | 保存する | 渡す |
| 操作した要素の文言（100文字まで） | 保存する | 渡す |
| 依頼の内容と質問（`request`と`ask`の`message`） | 保存する（操作の一部） | 渡す |
| LLMのメモ（`note`） | 保存する | 渡す |
| 利用者の回答（`answer`） | 保存する | 渡す |
| 結果（`result`） | 保存する | 渡す |
| モデル、effort、プロンプトのバージョン、トークン数、時間 | 保存する | 渡さない |

LLMには、これに加えて、これまでの目的と、最新の画面のタイトルと構造を渡す。

## 返答の検証

LLMの返答は、次を検証してから返す。

- `type`が7つの操作（[api.md](../api.md)の`action`）のどれかである
- 操作の種類と、要素のインデックス（`target`）の有無が整合している。`click`と`input`にはインデックスがあり、`request`はハイライトできる要素があるときのみインデックスを持ち、ほかの種類にはない
- `target`が、送信された画面の中に存在する
- 種類ごとに許可された項目のみが含まれている（`label`は`click`、`input`、`request`のみ、`value`は`input`のみ、`options`は`ask`のみで2〜4つ）
- 長さが上限（[api.md](../api.md)の長さの上限）に収まっている

## サービスの分け方

annai APIとLLM Gatewayは1つのサービスにし、LLM Gatewayの役割を、APIの中のLLMの呼び出しの部分に担当させる。境界を維持しておけば、後で別のサービスに切り出せる（境界の維持の方法は[ガイドラインのstructure.md](../../guidelines/backend/structure.md)）。

| 切り出す条件 | 切り出すときの構成 |
|---|---|
| LLMを使うサービスが2つ以上になる | LLMの呼び出しの部分を、別のサービス（LLM Gateway）に移す |
| キーやコストの上限を、1か所でまとめて管理する必要が生じる | annai APIの側には、HTTPでLLM Gatewayを呼ぶ実装を置く。処理の流れは変わらない |
| LLMの呼び出しのみを、別にスケールする必要が生じる | 同上 |

## 未決事項

- **LLMの返答が検証に失敗したときに、リトライするか、判断できないと伝えるか**：決まるまでは、サーバーはリトライせず502（`invalid-answer`）を返し、クライアントが同じキーで再送する。スキーマに合わずに生成が停止したとき（`schema_enforcement_failed`）のみ、サーバーが1回リトライする（[llm.md](llm.md)）
- **認証と利用枠**：利用者の識別方法と、1人あたりの上限（回数かコストか）の決定方法を決める。決まるまでは、1人の過剰な利用でLLMのコストが増大するのを防げない
