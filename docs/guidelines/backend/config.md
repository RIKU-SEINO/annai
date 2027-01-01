# 設定

設定の読み込み元を1か所にまとめ、キーをサーバーの外に出さない。

## 原則

1. **設定は起動時に1回のみ読み込み、コンポーネントに渡す**
2. **キーはサーバーの外に出さない**：コミットしない、ログに出力しない、ブラウザに渡さない

## 場面ごとのルール

### 設定を追加するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 環境変数から起動時に1回のみ読み込み、構造体にして各コンポーネントに渡す | 必須 | どの設定を使っているかを1か所で確認できるようにする |
| コンポーネントの中で、環境変数を直接読み込まない | 必須 | テストで設定を差し替えやすくする |
| 必須の設定がない場合は、起動を中止する | 必須 | 起動した後に失敗しないようにする |

### キーを扱うとき

| ルール | 強さ | 理由 |
|---|---|---|
| LLMとLangfuseのキーは、サーバーのみで読み込む。ブラウザで動くコードに書かない | 必須 | キーを利用者のブラウザに渡さない |
| キーをコミットしない。ログに出力しない | 必須 | 同上 |
| ホストで使う`.env`は`.gitignore`に追加する | 必須 | 誤ってコミットしない |
| 本番のキーはSSM Parameter Storeに置き、起動時に1回のみ読み込む | 必須 | [設計のinfrastructure.md](../../design/backend/infrastructure.md)に従う |
| キーの値を、Terraformのコードにも状態ファイルにも残さない。Terraformはパラメータの名前と種類のみを定義し、値は手動で設定する | 必須 | 状態ファイルは値を平文で保持するため、状態ファイルを漏えいの経路にしない |

## 例

```go
// ✓ 起動時に読み込み、コンポーネントには値として渡す
type Config struct {
    Addr string
    LLM  llm.Config
}

func Load() (Config, error) {
    // 本番で SSM Parameter Store の値をどう読み込むかは、実装するときに決める
    key := os.Getenv("LLM_API_KEY")
    if key == "" {
        return Config{}, &Error{Key: "LLM_API_KEY", Reason: "required"}
    }
    return Config{Addr: os.Getenv("ADDR"), LLM: llm.Config{APIKey: key, Model: os.Getenv("LLM_MODEL")}}, nil
}

// ✗ コンポーネントの中で環境変数を読み込んでいる
func (n *Navigator) Decide(...) {
    model := os.Getenv("LLM_MODEL")
}
```
