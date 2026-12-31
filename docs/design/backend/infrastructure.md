# 本番の構成（仮）

annai APIをどこで、どう動かすかを決める。MVPのうちは使う量が少ないので、使った分だけ払う形にする。仮置きで、使い方が分かってきたら見直す。

## 要点

1. **AWSの東京リージョンに置く**：利用者が日本にいる。LangfuseもJPリージョンを使う
2. **Lambdaで動かす**：使われない間はコストがほぼかからない。Lambda Web Adapterを使い、コードは普通のHTTPサーバーのままにする
3. **Terraformで定義する**：手作業で作らず、dev と prod を同じ定義から作る

認証と利用枠が決まるまでは、prodを公開しない。Function URLには認証がなく、URLが知られると誰でもLLMを呼べてコストがかかる。devも同じなので、次の3つでコストの上限を決めておく。

- Lambdaの同時実行の上限（予約済みの同時実行）
- AWSの予算のアラート
- LLMの会社の側の、月の使用上限

## 全体像

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: annai APIを東京リージョンのLambdaで動かし、外部はLLMとLangfuseだけであることを示す（仮置き）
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
  FN -->|起動時にキーを読む| SSM
  FN -->|ログを出す| CW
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
| 実行環境 | Lambda（Go、arm64）＋ Lambda Web Adapter | 使った分だけ払う。Web Adapterで、`http.Server`のコードがそのまま動き、後でコンテナに移ってもコードが変わらない |
| 時間の上限 | LLMでの1回の判断（リトライとフォールバックを含む）60秒 ≤ リクエスト全体100秒 < Lambdaの上限110秒 ≤ 「処理中」の印の期限120秒 | 全体の上限を超えたら、サーバーが503（`Retry-After`付き）を返す。Lambdaに止められる前に返答を書くため。印の期限をLambdaの上限以上にするのは、処理の途中で印が切れて、同じリクエストを2回処理しないため（[api.md](../api.md)の再送）。全体の上限と印の期限の関係は、設定を読むときに確かめる |
| エンドポイント | Lambda Function URL。CORSはアプリが扱い、埋め込み部品の導入先のオリジンを許可する（拡張機能は背景のスクリプトから送るので要らない）。Function URLのCORSの設定は使わない。両方で付けると、ヘッダーが二重になる | API Gatewayは応答を30秒までしか待てない。LLMの呼び出しは、深く考えると30秒を超えうる |
| DB | DynamoDB（オンデマンド） | 使った分だけ払う。TTLで、Runが終わった後に自動で消せる |
| キーの保管 | SSM Parameter Store（SecureString）。Terraformはパラメータの名前と種類だけを定義し、値はAWSのCLIかコンソールで手動で設定する。Terraformは値の変更を無視する | 標準の枠なら無料。キーの値が、リポジトリにもTerraformの状態ファイルにも残らない。起動時に1回読むガイドライン（[config.md](../../guidelines/backend/config.md)）に合う |
| LLM | Claude API（Anthropic直接）。設計の文書で「LLM」と書いたものは、これを指す | 実験で検証した機能（サーバー側のフォールバック、構造化出力）が、そのまま使える |
| 記録 | CloudWatch Logs、Langfuse（JPリージョン）。CloudWatch Logsには保存期間を付ける（既定では消えない） | ログはLambdaの標準。LLMの評価と使用量はLangfuse（[llm.md](llm.md)） |
| Langfuseの料金 | クラウドの無料枠（Hobby：月5万ユニット、閲覧30日、2人まで） | 本番の記録は1つのRunで数ユニットなので、MVPの量なら収まる |
| 定義 | Terraform | 広く使われ、AWS以外のサービスも同じツールで扱える |
| 環境 | dev と prod | 最初はこれで足りる |

## 見直す目安

| 状況 | 見直し |
|---|---|
| 常に一定以上のリクエストが来て、Lambdaのコストがコンテナより高くなった | ECS Fargateに移す。コードはほぼ変わらない |
| 返答の後に続けたい処理（記録の送信など）が増えた | 同上 |
| 公開エンドポイントに、流量の制限やWAFが要るようになった | 前にCloudFrontを置く |
| キーが増えた、またはキーを共有する人が増えた | sopsで暗号化してコミットし、Terraformから入れる。復号した値が状態ファイルに残らない方法（write-only引数など）を検証してから移る |
| 利用者や導入先から、データの扱い（ゼロデータ保持など）を強く求められた。または、Amazon BedrockでSonnetを日本の中で動かせるようになった（`jp.`のモデルIDが出た） | LLMをAmazon Bedrock経由に替える。AWSがデータを処理し、キーの代わりにIAMで呼べる。ただし、サーバー側のフォールバックが使えず、スキーマに合わないときの扱いも変わるので、評価を回してから替える |

## 未決事項

- **独自のドメイン**：Function URLのままにするか、独自のドメインを付けるか
- **WAFと流量の制限**：認証と利用枠（[backend/README.md](README.md)）と一緒に決める
- **CloudWatch Logsの保存期間**：何日残すか
- **AWSのアカウントの分け方**：dev と prod を同じアカウントで名前を分けるか、アカウントを分けるか
