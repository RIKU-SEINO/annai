# APIの書き方

ブラウザ側とannai APIのやり取りの形を、TypeSpecの1か所で決め、Go、TypeScript、LLMの構造化出力がずれないようにする。何を返すか（エンドポイント、action、エラーの表）は[設計のapi.md](../design/api.md)で決め、この文書は書き方を決める。

## 原則

1. **形はTypeSpecの1か所で決める**：Go、TypeScript、LLMの構造化出力の型は、すべてそこから生成する
2. **互換を壊さない**：古いクライアント（更新されていない拡張機能など）が利用者の手元に残るので、項目の追加だけで変える
3. **エラーはRFC 9457の形で返す**：クライアントは`type`で見分け、内部の事情は返さない

## 場面ごとのルール

### APIの形を変えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| 形はTypeSpecに書き、OpenAPIとJSON Schemaを生成する。そこからGoのコード（oapi-codegen）とTypeScriptの型（openapi-typescript）を生成し、JSON SchemaはLLMの構造化出力にも使う。OpenAPIを手で書かない | 必須 | 形を1か所で決める |
| 生成したコード（Goの`handler/oapi`、TypeScriptの型）は手で直さない | 必須 | 生成し直すと消える |
| CIで生成し直し、差分が出たら止める | 必須 | TypeSpecと生成したコードのずれを防ぐ |
| CIで、生成したJSON Schemaが構造化出力で通るかを検証する | 必須 | 構造化出力が受け付けるのはJSON Schemaの一部だけ（[backend/llm.md](backend/llm.md)） |
| 先に[設計のapi.md](../design/api.md)を直し、同じPRでTypeSpecを直す | 必須 | 何を返すかは設計で決める |

TypeSpecは、`backend/`と`frontend/`のどちらにも属さないので、リポジトリの直下の`api/`に置く。

```
api/
  package.json        TypeSpecのコンパイラ
  tspconfig.yaml      生成の設定
  main.tsp            APIの形
  navigator.tsp       LLMの返答の形（構造化出力に使う）
  scripts/
    copy-schemas.mjs  生成したJSON Schemaを、構造化出力で読める形にしてbackend/へコピーする
  generated/          生成したもの（手で直さない。CIで差分を確認するのでコミットする）
    openapi.yaml      Goのコード（oapi-codegen）とTypeScriptの型（openapi-typescript）の元
    schemas/          JSON Schema。LLMの構造化出力に使う
```

| ルール | 強さ | 理由 |
|---|---|---|
| `backend/`と`frontend/`は、`api/generated/`から生成する。`main.tsp`を直接読まない | 必須 | 生成の手順を1つにする |
| `infra/llm`が使うJSON Schemaは、生成のときに`backend/`の中へコピーし、`go:embed`で読む | 必須 | `go:embed`はGoのモジュールの外のファイルを読めない |

### 名前を付けるとき

| ルール | 強さ | 理由 |
|---|---|---|
| JSONの項目名はsnake_caseにする（例：`run_id`） | 必須 | 設計の例と揃える |
| パスは複数形の名詞にし、動詞を入れない（例：`/runs/{run_id}/steps`） | 必須 | 何を作るかで読めるようにする |
| 列挙の値は小文字の英単語にする（例：`click`、`back`） | 必須 | 設計のactionの表と揃える |
| ドメインの用語は、[common.md](common.md)の対訳表に合わせる | 必須 | 文書、コード、APIで言葉を揃える |

### 項目を足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 項目の追加だけをする。項目の削除、名前の変更、意味の変更はしない | 必須 | 古いクライアントが壊れる |
| 足す項目は省略可能にする | 必須 | 古いクライアントは、その項目を送らない |
| 値がないときは、`null`ではなく項目ごと省く | 必須 | 「ない」の表し方を1つにする |
| クライアントは、知らない項目を無視する（知らない`type`の扱いは[設計のapi.md](../design/api.md)） | 必須 | サーバーを先に更新しても、古いクライアントが止まらない |
| 互換を壊す変更が要るときは、パスにバージョンを付ける形を設計で決めてから行う | 必須 | 古いクライアントを残したまま移れるようにする |
| 時刻はRFC 3339のUTCの文字列、IDは文字列にする | 必須 | 言語ごとの数値の扱いの差を避ける |

### 状態を変えるエンドポイントを足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| `POST`のエンドポイントには、`Idempotency-Key`ヘッダーを必須にする | 必須 | 再送で、LLMへの問い合わせと履歴の追加が二重にならないようにする（[設計のapi.md](../design/api.md)の再送） |
| 再送の扱いは、HTTPのミドルウェアで行う。usecaseとdomainには持ち込まない | 必須 | どのエンドポイントにも同じ扱いを付けられ、処理の本体は再送を知らずに済む |
| クライアントは、送り直すときに同じキーを使い、新しいリクエストでは新しいキーを作る | 必須 | 同じキーを別のリクエストに使うと、422になる |

### エラーを返すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 返す番号は、[設計のapi.mdのエラーの表](../design/api.md)に従う | 必須 | APIの約束事は設計で決める |
| 本文はRFC 9457の`application/problem+json`にし、`type`、`title`、`status`を入れる | 必須 | 標準の形にして、クライアントの処理を1つにする |
| `type`は`/problems/<名前>`の相対URIにする（例：`/problems/run-not-found`）。クライアントは`type`で見分ける | 必須 | `title`や`detail`の文言を変えても、クライアントが壊れない |
| `detail`は利用者に見せてよい日本語にする。画面の内容、目的の文、内部のエラー文を入れない。500でも、送り直してほしいことだけを書き、内部の詳細は入れない | 必須 | 内部の事情と利用者の入力を返さない |
| 503で、少し待てば使えるときは`Retry-After`を付ける | 必須 | クライアントが待つ時間を決められる |
| エラーの形もTypeSpecに書く | 必須 | 形を1か所で決める |

handlerでの変換は[backend/errors.md](backend/errors.md)に書く。

## 例

```json
{
  "type": "/problems/run-not-found",
  "title": "案内が見つかりません",
  "status": 404,
  "detail": "有効期限が切れたか、存在しない案内です。もう一度開始してください。"
}
```

```json
// ✗ 内部のエラー文と画面の内容を返している
{
  "type": "about:blank",
  "status": 502,
  "detail": "LLMの返答を読む: target 12 not in page: [12] 請求書の送付先 ..."
}
```
