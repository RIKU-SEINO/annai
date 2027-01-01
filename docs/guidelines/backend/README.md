# バックエンドのガイドライン

annai API（Go、`backend/`）の書き方を決める。目的は2つある。1つは、LLMや保存先を替えても中心のルールが崩れないようにすること。もう1つは、画面の内容を外部に漏らさないこと。

## 原則

1. **依存は内側に向ける**：判断はdomainに集め、外側の層は変換と連携だけを担当する
2. **外部連携は、インターフェース越しにする**：LLM、DynamoDB、時計などは、domainが定義したインターフェースの向こうに置く
3. **画面の内容を拡散させない**：ログ、エラー文、Langfuseに出力しない。保存はRunの有効期間だけにする

## リクエストを受けてからレスポンスを返すまで

「続ける」（新しい画面を受け取り、次の操作を返す）を例にする。

```mermaid
---
config:
  theme: redux-color
  layout: elk
  themeCSS: '.actor { fill: #FFFFFF !important; stroke: #28253D !important; stroke-width: 2px !important; } .messageLine1 { stroke: #999999 !important; }'
---
%% 目的: 「続ける」リクエストで、handlerは変換、usecaseは順番、domainはルール、infraは外部連携と役割が分かれることを示す
%% 読み手: annaiのバックエンドを実装する開発者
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
  Note over H: 生成した型をdomainの型に変換する
  H->>U: ContinueRun
  U->>R: Runを取得する
  U->>N: 目的、履歴、画面を渡す（Navigator）
  N->>C: プロンプトを組み立てて問い合わせる
  N-->>L: バージョンとトークン数を記録する
  N->>U: 操作と判断の記録（Decision）
  U->>D: 操作を履歴に追加する（画面にない要素のインデックスは拒否する）
  U->>R: 保存する（同時の更新は拒否する）
  U->>H: 操作
  Note over H: レスポンスかエラーの形式に変換する
```

- handlerは変換だけ、usecaseは順番だけ、domainはルール、infraは外部連携を担当する
- LLMの呼び出し方（プロンプト、SDK、リトライ）は、すべて`infra/llm`の中に置く。ほかの層は、呼び出した結果（操作と、バージョンやトークン数の記録）だけを受け取る

## どの文書を読むか

| 場面 | 文書 |
|---|---|
| 新しい処理やAPIのエンドポイントを追加する。外部のサービスを追加する | [structure.md](structure.md) |
| プロンプトやモデルを変更する。評価を実行する | [llm.md](llm.md) |
| エラーを返す。外部を呼び出す | [errors.md](errors.md) |
| ログを出力する | [logging.md](logging.md) |
| 設定やキーを追加する | [config.md](config.md) |
| 名前を付ける。整形とlintを実行する | [style.md](style.md) |
| APIのスキーマを変更する | [api.md](../api.md) |
| テストを書く | [test.md](test.md) |
| 開発環境（コンテナ、コマンドの実行方法）を確認する | [development.md](../development.md) |
| 画面の内容の扱いを確認する | [設計のprivacy.md](../../design/privacy.md) |
