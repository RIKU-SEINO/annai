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
| 画面の構造、URL、目的の文（goal）、LLMの返答の説明文、キーを出さない | 必須 | [設計のprivacy.md](../../design/privacy.md) |
| エラーは、handlerで1回だけ出す。途中の層では出さずにラップして返す | 必須 | 同じエラーが何度も出ないようにする（[errors.md](errors.md)） |

レベルの使い分け：

| レベル | 使うとき |
|---|---|
| Error | リクエストが失敗した |
| Warn | リトライなどで、続けられた |
| Info | Runの開始と終了、LLMの呼び出し |
| Debug | 手元で調べるときだけ |

### LLMを呼んだとき

| ルール | 強さ | 理由 |
|---|---|---|
| `Decision`を受け取ったusecaseで、モデル、effort、プロンプトのバージョン、トークン数、時間を1回だけ出す | 必須 | コストと遅さを追う（[llm.md](llm.md)）。`Decision`に必要な項目がそろっているので、1か所で出せば足りる |
| リトライやフォールバックは、`infra/llm`がcontextを渡してWarnで出す | 必須 | `infra/llm`の中でしか分からない出来事。`run_id`はcontextから自動で付く |
| Langfuseに送るものも、ログと同じルールに従う | 必須 | 画面の内容を外に残さない |

## 例

```go
// ✓ 記録してよい項目だけを出す
// run_id とリクエストのIDは、context からハンドラーが付ける
slog.InfoContext(ctx, "LLMを呼んだ",
    "model", d.Model, "effort", d.Effort, "prompt_version", d.PromptVersion,
    "input_tokens", d.InputTokens, "output_tokens", d.OutputTokens, "duration", d.Duration)

// ✗ 画面と目的の文（goal）を出している
slog.DebugContext(ctx, "LLMに送る", "goal", input.Goal, "page", input.Page)
```
