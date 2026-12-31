# テスト

ルールが壊れていないことを、外部のサービスに頼らず、速く何度でも確認できるようにする。LLMの答えの正しさは、テストではなく評価で測る。

## 原則

1. **ルールはdomainの単体テストで守る**：コンストラクタとメソッドのルールは、すべてテストを書く
2. **外部はフェイクに差し替える**：単体テストとCIから、LLMとAWSを呼ばない
3. **LLMの正しさは評価で測る**：テストでは確認しない

## 層ごとに何を確認するか

| 層 | 確認すること | 方法 |
|---|---|---|
| domain | コンストラクタとメソッドのルール | 単体テスト。テーブル駆動 |
| usecase、handler | 呼ぶ順番、型の変換、エラーの返し方 | 単体テスト。内側をフェイクに差し替える |
| idempotency | 同じキーで保存した返答を返す、処理中は409、処理中の期限が過ぎたら受け付ける、本文が違えば422 | `httptest`。Storeをフェイクに差し替える |
| infra | 外部とのやり取りの変換 | DynamoDBは結合テスト。LLMはSDKのクライアントを差し替える |

## 場面ごとのルール

### テストを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| 準備、実行、確認（Arrange、Act、Assert）の順に書く | 必須 | 何を確認しているかを読みやすくする |
| 同じ処理を入力だけ変えて確認するときは、テーブル駆動にする | 必須 | ルールの追加が1行で済む |
| `t.Run`の名前は、「<条件>とき、<期待結果>」の形で日本語で書く（例：`clickに番号がないとき、ErrInvalidActionを返す`） | 必須 | 失敗したときに、どの条件でどの結果が崩れたかが名前だけで分かる。形が揃うと、抜けている条件にも気づきやすい |
| エラーは文言ではなく、`errors.Is`と`errors.As`で確認する | 必須 | 文言を変えても壊れない |
| テストのデータに、利用者の画面や実在の個人情報を使わない | 必須 | [設計のprivacy.md](../../design/privacy.md) |

### 外部を差し替えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| フェイクは手で書く。モックのライブラリは使わない | 必須 | インターフェースが小さいので、手で書くほうが読みやすい |
| 時刻とIDは、`Clock`と`IDGenerator`のフェイクで固定する | 必須 | 期限の判定などを、毎回同じ結果にする |
| 単体テストから、LLMとAWSを呼ばない | 必須 | 速く、無料で、結果が揺れないようにする |

### CIで回すとき

| ルール | 強さ | 理由 |
|---|---|---|
| すべてのPRで、単体テストを`-race`付きで回す | 必須 | 並行処理の誤りを早く見つける |
| DynamoDBの結合テストは、単体テストと分けて回せるようにし、CIでも回す | 必須 | 手元では速い単体テストだけを回せる |
| 評価はCIで自動では回さない。プロンプトやモデルを変えたPRで、手で回す | 必須 | LLMのコストがかかる |

評価の回し方は[llm.md](llm.md)に書く。

## 例

```go
// ✓ テーブル駆動で、「<条件>とき、<期待結果>」の名前を付ける
func TestNewAction(t *testing.T) {
    target := 3
    tests := []struct {
        name   string
        typ    run.ActionType
        target *int
        want   error
    }{
        {"clickに番号があるとき、Actionを作れる", run.Click, &target, nil},
        {"clickに番号がないとき、ErrInvalidActionを返す", run.Click, nil, run.ErrInvalidAction},
        {"backに番号があるとき、ErrInvalidActionを返す", run.Back, &target, run.ErrInvalidAction},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            _, err := run.NewAction(tt.typ, tt.target, "", "", "")
            if !errors.Is(err, tt.want) {
                t.Fatalf("err = %v, want %v", err, tt.want)
            }
        })
    }
}
```

```go
// ✓ 手で書いたフェイク
type fakeNavigator struct {
    decision run.Decision
    err      error
}

func (f *fakeNavigator) Decide(ctx context.Context, input run.NavigationInput) (run.Decision, error) {
    return f.decision, f.err
}
```

```go
// ✗ 単体テストから本物の LLM を呼んでいる。遅く、コストがかかり、結果が揺れる
navigator := llm.NewNavigator(llm.Config{APIKey: os.Getenv("LLM_API_KEY")})

// ✗ 名前に期待結果がない。何が返れば正しいのかが分からない
t.Run("clickの番号", func(t *testing.T) { ... })

// ✗ 文言でエラーを確認している
if err.Error() != "clickに番号がない" { ... }
```
