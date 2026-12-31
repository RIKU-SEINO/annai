# エラー

失敗したときに、利用者には分かる言葉で伝え、開発者には原因を追える手がかりを残す。

## 原則

1. **エラーはラップして上に返し、handlerで1回だけ返答に変える**
2. **利用者に見せる文と、内部のエラー文を分ける**：内部の事情を利用者に見せない
3. **エラー文に画面の内容を入れない**：エラー文はログに出る

## 場面ごとのルール

### エラーを返すとき

| ルール | 強さ | 理由 |
|---|---|---|
| `fmt.Errorf("〜: %w", err)`でラップし、何をしていたかを書く。ドメインのエラーもラップする | 必須 | どこで失敗したかを追え、`errors.Is`でも見分けられる |
| ドメインのエラーはdomainで定義し、`errors.Is`と`errors.As`で見分ける | 必須 | 文字列で判定しない |
| エラー文に、画面の構造、目的の文（goal）、LLMの返答を入れない | 必須 | エラー文はログに出る |
| `panic`は使わない。起動時に続けられないときだけ使ってよい | 必須 | 1つのリクエストの失敗で、サーバーを止めない |
| handlerの外側にrecoverのミドルウェアを置き、panicを500に変えてログに出す | 必須 | ライブラリの中のpanicでも、サーバーを止めない |
| infraは、SDKのエラーをdomainのエラーに変えて返す | 必須 | handlerがSDKを知らずに、返答を選べる |
| `infra/dynamodb`で、保存した値がコンストラクタを通らなかったときは、domainのエラーをラップしない（`%v`で文に含める） | 必須 | 保存したデータの壊れは、こちらの誤り（500）。`%w`でラップすると、LLMの誤り（502）や入力の誤り（400）と見分けられない |

### HTTPの返答に変えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| どの状況で何番を返すかは、[設計のapi.mdのエラーの表](../../design/api.md)に従う | 必須 | APIの約束事は設計で決める |
| 表の1行に、domainのエラーを1つ対応させる（下の表） | 必須 | handlerが`errors.Is`と`errors.As`だけで返答を選べる |
| 形はRFC 9457に従う（[api.md](../api.md)）。500では詳細を返さず、ログに残す | 必須 | 内部の事情を利用者に見せない |

| 設計の状況 | domainのエラー |
|---|---|
| 入力がルールに合わない（コンストラクタの検証に失敗した） | `ErrInvalidInput` |
| Runが見つからない | `ErrNotFound` |
| 同じRunが同時に更新された | `ErrConflict` |
| 利用上限を超えた | `ErrLimitExceeded` |
| LLMの返答がルールに合わない | `ErrInvalidAction`、`ErrTargetNotOnPage` |
| LLMが混んでいる | `*BusyError` |
| LLMが使えない | `ErrNavigatorUnavailable` |

再送の行（同じ`Idempotency-Key`が処理中の409、本文が違うときの422）と、`Idempotency-Key`がないときの400は、domainのエラーを通さず、`idempotency`のミドルウェアが直接返す。

### 外部を呼ぶとき

| ルール | 強さ | 理由 |
|---|---|---|
| DynamoDB、LLMなど、外部連携には必ずcontextを渡す | 必須 | 取り消しと時間切れを伝える |
| LLMの呼び出しには、上限の時間を付ける。値は設定で決め、Lambdaの上限時間より短くする | 必須 | 1つの遅い呼び出しで、リクエストを待たせ続けない。Lambdaより先に時間切れを扱い、エラーとして返せる |
| リクエストが取り消されたら（接続が切れたら）、contextの取り消しで、LLMの呼び出しも止める | 必須 | 無駄なコストをかけない |

## 例

```go
// ✓ 何をしていたかを書いてラップする。画面や返答の内容は入れない
if err != nil {
    return run.Decision{}, fmt.Errorf("LLMの返答を読む: %w", err)
}

// ✗ 返答の本文をエラー文に入れている。ログに画面の内容が残る
if err != nil {
    return run.Decision{}, fmt.Errorf("返答を読めない: %s: %w", body, err)
}
```

```go
// ✓ handler で、domain のエラーを返答に変える
func toProblem(err error) oapi.ContinueRunResponseObject {
    var busy *run.BusyError
    switch {
    case errors.Is(err, run.ErrInvalidInput):
        return badRequest()
    case errors.Is(err, run.ErrNotFound):
        return notFound()
    case errors.Is(err, run.ErrConflict):
        return conflict()
    case errors.Is(err, run.ErrTargetNotOnPage), errors.Is(err, run.ErrInvalidAction):
        return badGateway()
    case errors.As(err, &busy):
        return unavailable(busy.RetryAfter)
    case errors.Is(err, run.ErrNavigatorUnavailable):
        return unavailable(0)
    default:
        return internalError()
    }
}
```
