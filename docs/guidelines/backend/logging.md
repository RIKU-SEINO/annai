# ログ

1つのRunの流れと、LLMのコストと遅さを、後から追えるようにする。そのうえで、画面の内容は残さない。

## 原則

1. **項目で検索できる形で出す**：`slog`のJSONにする
2. **1つのRunを追えるようにする**：毎回`run_id`とリクエストのIDを入れる
3. **画面の内容は出さない**：ログにもLangfuseにも

## 全体像

| 出すもの | 出さないもの |
|---|---|
| `run_id`、リクエストのID、エラーの種類 | 画面の構造、URL |
| モデル、プロンプトのバージョン、トークン数、時間 | 目的の文（goal） |
| 処理の開始と終了 | LLMの返答の説明文、キー |

## 場面ごとのルール

### ログを出すとき

| ルール | 強さ | 理由 |
|---|---|---|
| `slog`のJSONで出す | 必須 | 項目で検索できるようにする |
| `run_id`とリクエストのIDはcontextに載せ、slogのハンドラーで毎回自動で付ける。ログは`slog.InfoContext`のようにcontextを渡して出す | 必須 | 1つのRunの流れを追えるようにする。付け忘れを防ぐ |
| メッセージは英語で、小文字の`<名詞> <過去分詞>`の形にする（例：`run started`、`request failed`）。値はメッセージに入れず、項目に出す | 必須 | 決まったメッセージで検索し、項目で絞り込める |
| 時間の項目は、名前に単位を付け、整数で出す（例：`duration_ms`） | 必須 | `time.Duration`はJSONでナノ秒の整数になり、読み違える |
| `slog`の`WithGroup`は使わない | 必須 | 自動で付ける`run_id`と`request_id`が、グループの下に入って検索できなくなる |
| 画面の構造、URL、目的の文（goal）、LLMの返答の説明文、キーを出さない | 必須 | [設計のprivacy.md](../../design/privacy.md) |
| リクエストのパスを、そのままログに出さない。`run_id`は、UUIDとして読めた値をcontextに載せて出す | 必須 | パスには、クライアントが送った任意の文字列が入りうる |
| エラーは、handlerで1回だけ出す。途中の層では出さずにラップして返す | 必須 | 同じエラーが何度も出ないようにする（[errors.md](errors.md)） |

レベルの使い分け：

| レベル | 使うとき |
|---|---|
| Error | サーバーの側の誤りでリクエストが失敗した（500番台） |
| Warn | リトライなどで、続けられた |
| Info | Runの開始、LLMの呼び出し、利用者の側の誤りでリクエストが失敗した（400番台） |
| Debug | 手元で調べるときだけ |

### LLMを呼んだとき

| ルール | 強さ | 理由 |
|---|---|---|
| `Decision`を受け取ったusecaseで、モデル、effort、プロンプトのバージョン、読み取り方（`format`。画面から取る）、トークン数、時間を1回だけ出す | 必須 | コストと遅さを追う（[llm.md](llm.md)）。usecaseには`Decision`と画面がそろっているので、1か所で出せば足りる |
| リトライやフォールバックは、`infra/llm`がcontextを渡してWarnで出す（`llm retried`、`llm fell back`） | 必須 | `infra/llm`の中でしか分からない出来事。`run_id`はcontextから自動で付く |
| Langfuseに送るものも、ログと同じルールに従う | 必須 | 画面の内容を外に残さない |

## 例

```go
// ✓ 記録してよい項目だけを出す
// run_id とリクエストのIDは、context からハンドラーが付ける
slog.InfoContext(ctx, "navigator decided",
    "model", d.Model, "effort", d.Effort, "prompt_version", d.PromptVersion,
    "input_tokens", d.InputTokens, "output_tokens", d.OutputTokens, "duration_ms", d.Duration.Milliseconds())

// ✗ 画面と目的の文（goal）を出している
slog.DebugContext(ctx, "navigator called", "goal", input.Goal, "page", input.Page)
```
