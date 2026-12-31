# バックエンドのガイドライン

annai API（Go、`backend/`）の書き方を決める。目的は2つある。LLMや保存先を替えても中心のルールが崩れないようにすること。画面の内容を外に漏らさないこと。

## 原則

1. **依存は内側に向ける**：判断はdomainに集め、外側の層は変換と連携だけをする
2. **外部連携は、インターフェース越しにする**：LLM、DynamoDB、時計などは、domainが決めたインターフェースの向こうに置く
3. **画面の内容を広げない**：ログ、エラー文、Langfuseに出さない。保存はRunの間だけにする

## リクエストが入ってから返るまで

「続ける」（新しい画面を受け取り、次の操作を返す）を例にする。

```mermaid
---
config:
  theme: redux-color
  layout: elk
  themeCSS: '.actor { fill: #FFFFFF !important; stroke: #28253D !important; stroke-width: 2px !important; } .messageLine1 { stroke: #999999 !important; }'
---
%% 目的: 「続ける」リクエストで、handlerは変換、usecaseは順番、domainはルール、infraは外部連携と役割が分かれることを示す
%% 読み手: annaiのバックエンドを書く人
sequenceDiagram
  box rgb(255,247,237) annai API
    participant H as handler
    participant U as usecase
    participant D as domain（Run）
    participant R as infra/dynamodb
    participant N as infra/llm
  end
  box rgb(245,243,255) 外部のサービス
    participant C as LLM
    participant L as Langfuse
  end
  Note over H: 生成した型をdomainの型に変える
  H->>U: ContinueRun
  U->>R: Runを取り出す
  U->>N: 目的、履歴、画面を渡す（Navigator）
  N->>C: プロンプトを作って問い合わせる
  N-->>L: バージョンとトークン数を記録する
  N->>U: 操作と記録（Decision）
  U->>D: 操作を履歴に足す（画面にない番号は断る）
  U->>R: 保存する（同時の更新は断る）
  U->>H: 操作
  Note over H: 返答かエラーの形に変える
```

- handlerは変換だけ、usecaseは順番だけ、domainはルール、infraは外部連携、と役割が分かれる
- LLMの呼び方（プロンプト、SDK、リトライ）は、すべて`infra/llm`の中にある。ほかの層は、呼んだ結果（操作と、バージョンやトークン数の記録）だけを受け取る

## どの文書を読むか

| 場面 | 文書 |
|---|---|
| 新しい処理やAPIのエンドポイントを足す。外部のサービスを足す | [structure.md](structure.md) |
| プロンプトやモデルを変える。評価を回す | [llm.md](llm.md) |
| エラーを返す。外部を呼ぶ | [errors.md](errors.md) |
| ログを出す | [logging.md](logging.md) |
| 設定やキーを足す | [config.md](config.md) |
| 名前を付ける。整形とlint | [style.md](style.md) |
| APIの形を変える | [api.md](../api.md) |
| テストを書く | [test.md](test.md) |
| 開発環境（コンテナ、コマンドの動かし方） | [development.md](../development.md) |
| 画面の内容の扱いを確認する | [設計のprivacy.md](../../design/privacy.md) |
