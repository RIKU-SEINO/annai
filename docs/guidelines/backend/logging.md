# ログ

1つのRunの処理の流れと、LLMのコストとレイテンシを、後から追跡できるようにする。そのうえで、画面の内容は残さない。

## 原則

1. **項目で検索できる形式で出力する**：`slog`のJSONにする
2. **1つのRunを追跡できるようにする**：毎回`run_id`とリクエストのIDを含める
3. **画面の内容は出力しない**：ログにもLangfuseにも出力しない

## 全体像

| 出力する項目 | 出力しない項目 |
|---|---|
| `run_id`、リクエストのID、エラーの種類 | 画面の構造、URL |
| モデル、プロンプトのバージョン、トークン数、時間 | 目的の文（goal） |
| 処理の開始と終了 | LLMの返答の説明文、キー |

## 場面ごとのルール

### ログを出力するとき

| ルール | 強さ | 理由 |
|---|---|---|
| `slog`のJSONで出力する | 必須 | 項目で検索できるようにする |
| `run_id`とリクエストのIDはcontextに格納し、slogのハンドラーで毎回自動で付与する。ログは`slog.InfoContext`のようにcontextを渡して出力する | 必須 | 1つのRunの処理の流れを追跡できるようにする。付与の漏れを防ぐ |
| メッセージは英語で、小文字の`<名詞> <過去分詞>`の形式にする（例：`run started`、`request failed`）。値はメッセージに含めず、項目に出力する | 必須 | 決まったメッセージで検索し、項目で絞り込める |
| 時間の項目は、名前に単位を付け、整数で出力する（例：`duration_ms`） | 必須 | `time.Duration`はJSONでナノ秒の整数になり、読み違える |
| `slog`の`WithGroup`は使わない | 必須 | 自動で付与する`run_id`と`request_id`が、グループの下に入り、検索できなくなる |
| 画面の構造、URL、目的の文（goal）、LLMの返答の説明文、キーを出力しない | 必須 | [設計のprivacy.md](../../design/privacy.md)に従う |
| リクエストのパスを、そのままログに出力しない。`run_id`は、UUIDとして解析できた値をcontextに格納して出力する | 必須 | パスには、クライアントが送信した任意の文字列が含まれうる |
| エラーは、handlerで1回だけ出力する。途中の層では出力せずにラップして返す | 必須 | 同じエラーが何度も出力されないようにする（[errors.md](errors.md)） |

レベルの使い分け：

| レベル | 使うとき |
|---|---|
| Error | サーバーの側の誤りでリクエストが失敗したときに使う（500番台） |
| Warn | リトライなどで、処理を継続できたときに使う |
| Info | Runの開始、LLMの呼び出し、利用者の側の誤りでリクエストが失敗したときに使う（400番台） |
| Debug | ホストで調査するときだけ使う |

### LLMを呼び出したとき

| ルール | 強さ | 理由 |
|---|---|---|
| `Decision`を受け取ったusecaseで、モデル、effort、プロンプトのバージョン、取得形式（`format`。画面から取得する）、トークン数、時間を1回だけ出力する | 必須 | コストとレイテンシを追跡する（[llm.md](llm.md)）。usecaseには`Decision`と画面が揃っているため、1か所で出力すれば足りる |
| リトライやフォールバックは、`infra/llm`がcontextを渡してWarnで出力する（`llm retried`、`llm fell back`） | 必須 | リトライやフォールバックは、`infra/llm`の中でしか検知できない。`run_id`はcontextから自動で付与される |
| Langfuseに送信する項目も、ログと同じルールに従う | 必須 | 画面の内容を外部に残さない |

## 例

```go
// ✓ 記録してよい項目だけを出力する
// run_id とリクエストのIDは、context からハンドラーが付与する
slog.InfoContext(ctx, "navigator decided",
    "model", d.Model, "effort", d.Effort, "prompt_version", d.PromptVersion,
    "input_tokens", d.InputTokens, "output_tokens", d.OutputTokens, "duration_ms", d.Duration.Milliseconds())

// ✗ 画面と目的の文（goal）を出力している
slog.DebugContext(ctx, "navigator called", "goal", input.Goal, "page", input.Page)
```
