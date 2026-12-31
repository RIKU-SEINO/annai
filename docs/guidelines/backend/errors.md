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
| エラーの文は英語で書き、小文字で始め、句点を付けない（staticcheckのST1005で検証する） | 必須 | 利用者には見せず、開発者と監視が読む。依存するライブラリのエラーとつないでも言語が混ざらない。決まった語で検索できる |
| エラーの文は、下の「エラーの文の形」に合わせる | 必須 | どのパッケージのエラーでも、同じ読み方と検索ができる |
| ドメインのエラーはdomainで定義し、`errors.Is`と`errors.As`で見分ける | 必須 | 文字列で判定しない |
| エラー文とエラーの型のフィールドに、画面の構造、目的の文（goal）、URL、LLMの返答を入れない | 必須 | エラーはログに出る |
| `panic`は使わない。起動時に続けられないときだけ使ってよい | 必須 | 1つのリクエストの失敗で、サーバーを止めない |
| recoverのミドルウェアは、リクエストのログの内側に置き、panicを500に変えて、スタックトレースと一緒にログに出す。`http.ErrAbortHandler`はそのまま投げ直す。すでに返答を書き始めていたら、500を書かない | 必須 | ライブラリの中のpanicでも、サーバーを止めない。`request_id`付きで原因を追える |
| サーバーの状態が想定と違うとき（例：結果を記録する手順がない）は、`ErrInvalidInput`を使わない | 必須 | `ErrInvalidInput`は400になり、利用者の誤りに見えてしまう |
| domain以外のパッケージ（infra、config）も、自分のエラーの型を`errors.go`に定義し、`errors.New`や`fmt.Errorf`だけで作ったエラーを返さない（例：`dynamodb.OpError`、`llm.APIError`、`config.Error`） | 必須 | 監視とテストで、エラーの種類と状況（操作、テーブル、ステータスなど）を値で取り出せる |
| infraのエラーの型は、SDKのエラーから値（コード、ステータス、リクエストのID）だけを写して持つ。SDKのエラーを`Unwrap`で返さない | 必須 | SDKの型を外に出さない。SDKを替えても、外のコードが変わらない |
| infraのエラーが返答を変えるときは、`Unwrap`でdomainのエラーを返す（例：`llm.APIError`は`run.BusyError`か`run.ErrNavigatorUnavailable`を返す） | 必須 | handlerがinfraを知らずに、`errors.Is`と`errors.As`で返答を選べる |
| ログに出したい値を持つエラーの型には、`LogValue()`を付ける。handlerは`errors.As`で取り出し、`detail`のフィールドに出す | 必須 | 監視で、値ごとに集計し、絞り込める |
| `infra/dynamodb`で、保存した値が読めないか、コンストラクタを通らなかったときは、`CorruptItemError`を返し、domainのエラーにつながない | 必須 | 保存したデータの壊れは、こちらの誤り（500）。domainのエラーにつなぐと、LLMの誤り（502）や入力の誤り（400）と見分けられない |

### エラーの文の形

| 種類 | 形 | 例 |
|---|---|---|
| 値と型のエラー（`errors.New`、`Error()`） | `<パッケージ名>: <何が起きたか>` | `run: target not on page` |
| 値を持つ型のエラー | `<パッケージ名>: <何が起きたか> (<キー>=<値> ...)` に、元の原因を`: `でつなぐ | `dynamodb: operation failed (op=GetItem table=annai-runs code=ResourceNotFoundException): ...` |
| ラップ | `<何をしていたか>: %w`。動詞から始め、`failed to`は付けない | `start run: %w`、`decide next action: %w` |
| ルールの違反 | `<何が違反か>: %w`で、domainの値のエラーをラップする | `click without target: %w`、`empty goal: %w` |

利用者に見せる文（RFC 9457の`title`と`detail`）は、エラーの文とは別に日本語で持ち、すべて`handler/problem.go`に置く。

| 項目 | 形 | 例 |
|---|---|---|
| `title` | 何が起きたかを短く言い切る。句点を付けない | `混み合っています` |
| `detail` | 利用者が次にすることを書き、句点で終える。することがなければ省く | `しばらく待ってから、もう一度お試しください。` |

- です・ますで書き、尊敬語や謙譲語は使わない（例：`現在利用できません`）
- ヘッダーの名前や技術の用語を入れない
- 送り直してほしいときの文は、`しばらく待ってから、もう一度お試しください。`にそろえる

### HTTPの返答に変えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| どの状況で何番を返すかは、[設計のapi.mdのエラーの表](../../design/api.md)に従う | 必須 | APIの約束事は設計で決める |
| 表の各行に、domainのエラーを対応させる（下の表）。1つのdomainのエラーを、2つの行に対応させない | 必須 | handlerが`errors.Is`と`errors.As`だけで返答を選べる |
| 形はRFC 9457に従う（[api.md](../api.md)）。500ではエラーの文などの内部の詳細を返さず、ログに残す | 必須 | 内部の事情を利用者に見せない |
| problemを作る関数（`toProblem`）は、エラーを返答に変えるだけにし、ログは別の関数で出す。4xxはInfo、5xxはErrorで出す | 必須 | 変換をテストしやすくする。ログの出し方を1か所で決める |
| 仕組みのパッケージ（`idempotency`など）は、失敗の種類を返すだけにし、problem+jsonはhandlerだけが書く | 必須 | 利用者に見せる文と返答の形を1か所にまとめる |

| 設計の状況 | domainのエラー |
|---|---|
| 入力がルールに合わない（コンストラクタの検証に失敗した） | `ErrInvalidInput` |
| Runが見つからない | `ErrNotFound` |
| 同じRunが同時に更新された | `ErrConflict` |
| 終わったRunを続けようとした | `ErrRunEnded` |
| 画面の内容が大きすぎる（LLMが入力の大きさで断ったときも含む） | `ErrTooLarge` |
| 利用上限を超えた | `ErrLimitExceeded` |
| LLMの返答がルールに合わない | `ErrInvalidAction`、`ErrTargetNotOnPage` |
| LLMが混んでいる、LLMにつながらない | `*BusyError` |
| LLMが使えない | `ErrNavigatorUnavailable` |

次の返答は、domainのエラーを通さない。

| 返答 | 作るところ |
|---|---|
| `Idempotency-Key`がないか、UUIDの形でない（400） | `idempotency`のミドルウェアが失敗の種類（`idempotency.Failure`）を返し、handlerがproblemに変えて書く |
| 本文が読めない（400の`invalid-request`） | 同上 |
| 本文が上限を超えた（413） | 同上 |
| 同じ`Idempotency-Key`が処理中（409）、本文が違う（422） | 同上 |
| 再送の扱いの中で失敗した（500） | 同上 |
| どのエンドポイントにも当たらないパス（404の`not-found`） | handlerのルーターが書く |
| メソッドが違う（405の`method-not-allowed`） | 同上 |
| リクエスト全体の時間の上限を超えたときの503（`busy`、`Retry-After`付き） | handlerが書く |

### 外部を呼ぶとき

| ルール | 強さ | 理由 |
|---|---|---|
| DynamoDB、LLMなど、外部連携には必ずcontextを渡す | 必須 | 取り消しと時間切れを伝える |
| LLMでの1回の判断（リトライとフォールバックを含む）と、リクエスト全体には、上限の時間を付ける。値は設定で決め、関係（LLM ≤ 全体 < 印の期限）は設定を読むときに確かめる | 必須 | 1つの遅い呼び出しで、リクエストを待たせ続けない。Lambdaより先に時間切れを扱い、503として返せる。全体の上限を超えた処理は、どこで止まっても503にする |
| リクエストが取り消されたら（接続が切れたら）、contextの取り消しで、LLMの呼び出しも止める | 必須 | 無駄なコストをかけない |

## 例

```go
// ✓ 何をしていたかを書いてラップする。画面や返答の内容は入れない
if err != nil {
    return run.Decision{}, fmt.Errorf("parse answer: %w", err)
}

// ✗ 返答の本文をエラー文に入れている。ログに画面の内容が残る
if err != nil {
    return run.Decision{}, fmt.Errorf("parse answer %s: %w", body, err)
}
```

```go
// ✓ infra のエラーの型は、SDK のエラーから値だけを写し、Unwrap で domain のエラーを返す
type APIError struct {
    StatusCode int
    Type       string
    RequestID  string
    domain     error
}

func (e *APIError) Unwrap() error { return e.domain }

// ✗ SDK のエラーをそのまま包んでいる。外のコードが SDK の型に依存できてしまう
return fmt.Errorf("llm: api call failed: %w", sdkErr)
```

```go
// ✓ handler で、domain のエラーを problem に変える。ログは別の関数で出す
func toProblem(err error) problem {
    switch {
    case errors.Is(err, run.ErrInvalidInput):
        return invalidRequestProblem()
    case errors.Is(err, run.ErrNotFound):
        return newProblem(http.StatusNotFound, "run-not-found", "案内が見つかりません", "...")
    // ...
    default:
        return internalProblem()
    }
}
```
