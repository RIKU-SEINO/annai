# エラー

失敗したときに、利用者には理解できる言葉で伝え、開発者には原因を追跡できる手がかりを残す。

## 原則

1. **エラーはラップして呼び出し元に返し、handlerで1回のみレスポンスに変換する**
2. **利用者に表示する文と、内部のエラー文を分ける**：内部の詳細を利用者に表示しない
3. **エラー文に画面の内容を含めない**：エラー文はログに出力される

## 場面ごとのルール

### エラーを返すとき

| ルール | 強さ | 理由 |
|---|---|---|
| `fmt.Errorf("〜: %w", err)`でラップし、何をしていたかを書く。ドメインのエラーもラップする | 必須 | どこで失敗したかを追跡でき、`errors.Is`でも識別できる |
| エラーの文は英語で書き、小文字で始め、句点を付けない（staticcheckのST1005で検証する） | 必須 | 利用者には表示せず、開発者と監視が読む。依存するライブラリのエラーと連結しても言語が混在しない。決まった語で検索できる |
| エラーの文は、下の「エラーの文の形式」に合わせる | 必須 | どのパッケージのエラーでも、同じ読み方と検索ができる |
| ドメインのエラーはdomainで定義し、`errors.Is`と`errors.As`で識別する | 必須 | 文字列で判定しない |
| エラー文とエラーの型のフィールドに、画面の構造、目的の文（goal）、URL、LLMの返答を含めない | 必須 | エラーはログに出力される |
| `panic`は使わない。起動時に処理を継続できないときのみ使ってよい | 必須 | 1つのリクエストの失敗で、サーバーを停止させない |
| recoverのミドルウェアは、リクエストのログの内側に置き、panicを500に変換して、スタックトレースと一緒にログに出力する。`http.ErrAbortHandler`はそのまま再度panicさせる。すでにレスポンスの書き込みを開始していた場合は、500を書き込まない | 必須 | ライブラリの中のpanicであっても、サーバーを停止させない。`request_id`付きで原因を追跡できる |
| サーバーの状態が想定と違うとき（例：結果を記録するステップがない）は、`ErrInvalidInput`を使わない | 必須 | `ErrInvalidInput`は400に変換され、利用者の誤りに見える |
| domain以外のパッケージ（infra、config）も、自分のエラーの型を`errors.go`に定義し、`errors.New`や`fmt.Errorf`のみで生成したエラーを返さない（例：`dynamodb.OpError`、`llm.APIError`、`config.Error`） | 必須 | 監視とテストで、エラーの種類と状況（操作、テーブル、ステータスなど）を値で取り出せる |
| infraのエラーの型は、SDKのエラーから値（コード、ステータス、リクエストのID）のみをコピーして保持する。SDKのエラーを`Unwrap`で返さない | 必須 | SDKの型を外部に公開しない。SDKを替えても、外部のコードが変わらない |
| infraのエラーがレスポンスを左右するときは、`Unwrap`でdomainのエラーを返す（例：`llm.APIError`は`run.BusyError`か`run.ErrNavigatorUnavailable`を返す） | 必須 | handlerがinfraに依存せずに、`errors.Is`と`errors.As`でレスポンスを選択できる |
| ログに出力する値を保持するエラーの型には、`LogValue()`を実装する。handlerは`errors.As`で取り出し、`detail`のフィールドに出力する | 必須 | 監視で、値ごとに集計し、絞り込める |
| `infra/dynamodb`で、保存した値を読み込めないか、コンストラクタの検証に失敗したときは、`CorruptItemError`を返し、domainのエラーに連結しない | 必須 | 保存したデータの破損は、サーバー側の誤り（500）に該当する。domainのエラーに連結すると、LLMの誤り（502）や入力の誤り（400）と区別できない |

### エラーの文の形式

| 種類 | 形式 | 例 |
|---|---|---|
| 値と型のエラー（`errors.New`、`Error()`） | `<パッケージ名>: <何が起きたか>` | `run: target not on page` |
| 値を保持する型のエラー | `<パッケージ名>: <何が起きたか> (<キー>=<値> ...)` に、元の原因を`: `で連結する | `dynamodb: operation failed (op=GetItem table=annai-runs code=ResourceNotFoundException): ...` |
| ラップ | `<何をしていたか>: %w`。動詞から始め、`failed to`は付けない | `start run: %w`、`decide next action: %w` |
| ルールの違反 | `<何が違反か>: %w`で、domainの値のエラーをラップする | `click without target: %w`、`empty goal: %w` |

利用者に表示する文（RFC 9457の`title`と`detail`）は、エラーの文とは別に日本語で保持し、すべて`handler/problem.go`に置く。

| 項目 | 形式 | 例 |
|---|---|---|
| `title` | 何が起きたかを短く断定する。句点を付けない | `混み合っています` |
| `detail` | 利用者が次に実行する操作を書き、句点で終える。操作がなければ省略する | `しばらく待ってから、もう一度お試しください。` |

- です・ますで書き、尊敬語や謙譲語は使わない（例：`現在利用できません`）
- ヘッダーの名前や技術の用語を含めない
- 再送を促す文は、`しばらく待ってから、もう一度お試しください。`に統一する

### HTTPのレスポンスに変換するとき

| ルール | 強さ | 理由 |
|---|---|---|
| どの状況でどのステータスコードを返すかは、[設計のapi.mdのエラーの表](../../design/api.md)に従う | 必須 | APIの契約は設計で決める |
| 表の各行に、domainのエラーを対応させる（下の表）。1つのdomainのエラーを、2つの行に対応させない | 必須 | handlerが`errors.Is`と`errors.As`のみでレスポンスを選択できる |
| 形式はRFC 9457に従う（[api.md](../api.md)）。500ではエラーの文などの内部の詳細を返さず、ログに残す | 必須 | 内部の詳細を利用者に表示しない |
| problemを生成する関数（`toProblem`）は、エラーをレスポンスに変換することに限定し、ログは別の関数で出力する。4xxはInfo、5xxはErrorで出力する | 必須 | 変換をテストしやすくする。ログの出力方法を1か所で決める |
| 仕組みのパッケージ（`idempotency`など）は、失敗の種類を返すことに限定し、problem+jsonはhandlerのみが書き込む | 必須 | 利用者に表示する文とレスポンスの形式を1か所にまとめる |

| 設計の状況 | domainのエラー |
|---|---|
| 入力がルールに違反する（コンストラクタの検証に失敗した） | `ErrInvalidInput` |
| Runが見つからない | `ErrNotFound` |
| 同じRunが同時に更新された | `ErrConflict` |
| 終了したRunを続けようとした | `ErrRunEnded` |
| 画面の内容のサイズが上限を超える（LLMが入力のサイズを理由に拒否したときも含む） | `ErrTooLarge` |
| 利用上限を超えた | `ErrLimitExceeded` |
| LLMの返答がルールに違反する | `ErrInvalidAction`、`ErrTargetNotOnPage` |
| LLMが混雑している、LLMに接続できない | `*BusyError` |
| LLMを利用できない | `ErrNavigatorUnavailable` |

次のレスポンスは、domainのエラーを経由しない。

| レスポンス | 生成する箇所 |
|---|---|
| 再送を処理するミドルウェアが拒否するレスポンス（`Idempotency-Key`の誤り、本文の誤り、処理中、本文の不一致、内部の失敗） | `idempotency`のミドルウェアが失敗の種類（`idempotency.Failure`）を返し、handlerがproblemに変換して書き込む |
| どのエンドポイントにも該当しないパス（404の`not-found`）と、対応しないメソッド（405の`method-not-allowed`） | handlerのルーターが書き込む |
| リクエスト全体の時間の上限を超えたときの503（`busy`、`Retry-After`付き） | handlerが書き込む |

### 外部を呼び出すとき

| ルール | 強さ | 理由 |
|---|---|---|
| DynamoDB、LLMなど、外部連携には必ずcontextを渡す | 必須 | キャンセルとタイムアウトを伝播させる |
| LLMでの1回の判断とリクエスト全体には、時間の上限を設定する。値と関係は[infrastructure.md](../../design/backend/infrastructure.md)の時間の上限に合わせ、設定を読み込むときに検証する。全体の上限を超えた処理は、どの箇所で中断しても503を返す | 必須 | 1つの遅い呼び出しで、リクエストを待たせ続けない |
| リクエストがキャンセルされた場合（接続が切断された場合）は、contextのキャンセルで、LLMの呼び出しも中止する | 必須 | 無駄なコストをかけない |

## 例

```go
// ✓ 何をしていたかを書いてラップする。画面や返答の内容は含めない
if err != nil {
    return run.Decision{}, fmt.Errorf("parse answer: %w", err)
}

// ✗ 返答の本文をエラー文に含めている。ログに画面の内容が残る
if err != nil {
    return run.Decision{}, fmt.Errorf("parse answer %s: %w", body, err)
}
```

```go
// ✓ infra のエラーの型は、SDK のエラーから値のみをコピーし、Unwrap で domain のエラーを返す
type APIError struct {
    StatusCode int
    Type       string
    RequestID  string
    domain     error
}

func (e *APIError) Unwrap() error { return e.domain }

// ✗ SDK のエラーをそのままラップしている。外部のコードが SDK の型に依存できる
return fmt.Errorf("llm: api call failed: %w", sdkErr)
```

```go
// ✓ handler で、domain のエラーを problem に変換する。ログは別の関数で出力する
func toProblem(err error) problem {
    switch {
    case errors.Is(err, run.ErrInvalidInput):
        return invalidRequestProblem()
    case errors.Is(err, run.ErrNotFound):
        return newProblem(http.StatusNotFound, "run-not-found", "やり取りが見つかりません", "...")
    // ...
    default:
        return internalProblem()
    }
}
```
