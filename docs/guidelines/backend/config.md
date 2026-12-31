# 設定

設定の出どころを1か所にまとめ、キーをサーバーの外に出さない。

## 原則

1. **設定は起動時に1回だけ読み、部品に渡す**
2. **キーはサーバーの外に出さない**：コミットしない、ログに出さない、ブラウザに渡さない

## 場面ごとのルール

### 設定を足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 環境変数から起動時に1回だけ読み、構造体にして各部品に渡す | 必須 | どの設定を使っているかを1か所で読めるようにする |
| 部品の中で、環境変数を直接読まない | 必須 | テストで設定を差し替えやすくする |
| 必須の設定がなければ、起動を止める | 必須 | 動き出してから失敗しないようにする |

### キーを扱うとき

| ルール | 強さ | 理由 |
|---|---|---|
| LLMとLangfuseのキーは、サーバーだけで読む。ブラウザで動くコードに書かない | 必須 | キーを利用者の手元に出さない |
| キーをコミットしない。ログに出さない | 必須 | 同上 |
| 手元で使う`.env`は`.gitignore`に入れる | 必須 | 誤ってコミットしない |
| 本番のキーはSSM Parameter Storeに置き、起動時に1回だけ読む | 必須 | [設計のinfrastructure.md](../../design/backend/infrastructure.md) |
| キーの値を、Terraformのコードにも状態ファイルにも残さない。Terraformはパラメータの名前と種類だけを定義し、値は手動で設定する | 必須 | 状態ファイルは平文で値を持つので、そこを漏れる経路にしない |

## 例

```go
// ✓ 起動時に読んで、部品には値として渡す
type Config struct {
    Addr string
    LLM  llm.Config
}

func Load() (Config, error) {
    // 本番で SSM Parameter Store の値をどう読み込むかは、作るときに決める
    key := os.Getenv("LLM_API_KEY")
    if key == "" {
        return Config{}, &Error{Key: "LLM_API_KEY", Reason: "required"}
    }
    return Config{Addr: os.Getenv("ADDR"), LLM: llm.Config{APIKey: key, Model: os.Getenv("LLM_MODEL")}}, nil
}

// ✗ 部品の中で環境変数を読んでいる
func (n *Navigator) Decide(...) {
    model := os.Getenv("LLM_MODEL")
}
```
