# 本番の構成（仮）

annai APIの実行環境と構成を決める。MVPの間は利用量が少ないため、従量課金の構成にする。暫定の構成のため、利用の傾向が分かった時点で見直す。

## 要点

1. **AWSの東京リージョンに置く**：利用者が日本にいるためである。LangfuseもJPリージョンを使う
2. **Lambdaで動かす**：リクエストがない間はコストがほぼ発生しない。Lambda Web Adapterを使い、コードは通常のHTTPサーバーのままにする
3. **Terraformで定義する**：手作業で作成せず、dev と prod を同じ定義から作成する

認証と利用枠が決まるまでは、prodを公開しない。Function URLには認証がなく、URLが漏れると誰もがLLMを呼び出せるため、コストが発生する。devも同じ条件のため、次の3つでコストの上限を設定する。

- Lambdaの同時実行の上限（予約済みの同時実行）
- AWSの予算のアラート
- LLMの提供元で設定する、月の使用上限

## 全体像

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: annai APIを東京リージョンのLambdaで動かし、外部のサービスはLLMとLangfuseのみであることを示す（暫定）
%% 読み手: annaiの開発者
flowchart LR
  EXT["ブラウザ側（core）"]
  subgraph AWS["AWS（東京リージョン、Terraformで定義）"]
    URL["Lambda Function URL"]
    FN["Lambda（Go、arm64、Lambda Web Adapter）"]
    DB[("DynamoDB（オンデマンド、TTL）")]
    SSM["SSM Parameter Store（キー）"]
    CW["CloudWatch Logs"]
  end
  subgraph EXTN["外部のサービス"]
    CL["LLM"]
    LF["Langfuse（JPリージョン）"]
  end
  FN -->|起動時にキーを読み込む| SSM
  FN -->|ログを出力する| CW
  FN -->|バージョンとトークン数を記録| LF
  EXT <-->|HTTPS| URL
  URL <--> FN
  FN -->|履歴を読み書き| DB
  FN -->|次の操作を問い合わせる| CL
  style AWS fill:#FFF7ED,stroke:#FB923C
  style EXTN fill:#F5F3FF,stroke:#A78BFA
  linkStyle 0,1,2 stroke:#999
```

## 要素ごとの選択

| 要素 | 選択 | 理由 |
|---|---|---|
| 実行環境 | Lambda（Go、arm64）＋ Lambda Web Adapter | 従量課金で済む。Web Adapterで、`http.Server`のコードがそのまま動作し、後でコンテナに移行してもコードが変わらない |
| 時間の上限 | LLMでの1回の判断（リトライとフォールバックを含む）60秒 ≤ リクエスト全体100秒 < Lambdaの上限110秒 ≤ ロックの有効期限120秒。この大小関係は、設定を読み込むときに検証する | 全体の上限を超えた場合は、Lambdaに停止される前に503（`Retry-After`付き）を返す。ロックの有効期限の理由は[api.md](../api.md)の再送 |
| エンドポイント | Lambda Function URL。CORSはアプリが扱い、埋め込み部品の導入先のオリジンを許可する（拡張機能はbackground scriptから送信するため不要）。Function URLのCORSの設定は使わない。両方で付けると、ヘッダーが重複する | API Gatewayはレスポンスを30秒までしか待てない。LLMの呼び出しは、effortが高いと30秒を超えうる |
| DB | DynamoDB（オンデマンド） | 従量課金で済む。TTLで、Runが終了した後に自動で削除できる |
| キーの保管 | SSM Parameter Store（SecureString）。Terraformはパラメータの名前と種類のみを定義し、値はAWSのCLIかコンソールで手動で設定する。Terraformは値の変更を無視する | 標準の枠であれば無料で使える。キーの値が、リポジトリにもTerraformの状態ファイルにも残らない。起動時に1回読み込むガイドライン（[config.md](../../guidelines/backend/config.md)）に合う |
| LLM | Claude API（Anthropic直接）。設計の文書で「LLM」と書いたものは、これを指す | 実験で検証した機能（サーバー側のフォールバック、構造化出力）を、そのまま使える |
| 記録 | CloudWatch Logs、Langfuse（JPリージョン）。CloudWatch Logsには保存期間を設定する（既定では削除されない） | ログはLambdaの標準の出力先を使う。LLMの評価と使用量はLangfuseに記録する（[llm.md](llm.md)） |
| Langfuseの料金 | クラウドの無料枠（Hobby：月5万ユニット、閲覧30日、2人まで） | 本番の記録は1つのRunで数ユニットのため、MVPの利用量であれば収まる |
| 定義 | Terraform | 広く使われており、AWS以外のサービスも同じツールで扱える |
| 環境 | dev と prod | MVPの間はこの2つで足りる |

## 見直す目安

| 状況 | 見直す内容 |
|---|---|
| 常に一定以上のリクエストがあり、Lambdaのコストがコンテナより高くなる | ECS Fargateに移行する。コードはほぼ変わらない |
| レスポンスの後に続ける処理（記録の送信など）が増える | 同上 |
| 公開エンドポイントに、レート制限やWAFが必要になる | 前段にCloudFrontを置く |
| キーが増えるか、キーを共有する開発者が増える | sopsで暗号化してコミットし、Terraformから設定する。復号した値が状態ファイルに残らない方法（write-only引数など）を検証してから移行する |
| 利用者や導入先から、データの扱い（ゼロデータ保持など）を強く求められる。または、Amazon BedrockでSonnetを日本国内で実行できるようになる（`jp.`のモデルIDが提供される） | LLMをAmazon Bedrock経由に変更する。AWSがデータを処理し、キーの代わりにIAMで呼び出せる。ただし、サーバー側のフォールバックが使えず、スキーマに合わないときの扱いも変わるため、評価を実行してから変更する |

## 未決事項

- **独自のドメイン**：Function URLのままにするか、独自のドメインを設定するかを決める
- **WAFとレート制限**：認証と利用枠（[backend/README.md](README.md)）と一緒に決める
- **CloudWatch Logsの保存期間**：ログを保存する日数を決める
- **AWSのアカウントの分け方**：dev と prod を同じアカウントで名前により分けるか、アカウントを分けるかを決める
