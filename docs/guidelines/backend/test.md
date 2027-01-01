# テスト

ルールが壊れていないことを、外部のサービスに依存せず、高速に繰り返し検証できるようにする。LLMの回答の正しさは、テストではなく評価で測る。

## 原則

1. **ルールはdomainの単体テストで保証する**：コンストラクタとメソッドのルールは、すべてテストを書く
2. **外部はフェイクに差し替える**：単体テストとCIから、LLMとAWSを呼び出さない
3. **LLMの正しさは評価で測る**：テストでは検証しない

## 層ごとに何を検証するか

| 層 | 検証すること | 方法 |
|---|---|---|
| domain | コンストラクタとメソッドのルールを検証する | テーブル駆動の単体テストで検証する |
| usecase、handler | 呼び出しの順番、型の変換、エラーの返し方を検証する | 単体テストで、内側の層をフェイクに差し替えて検証する |
| idempotency | 同じキーでは保存したレスポンスを返すこと、処理中は409を返すこと、処理中の有効期限が過ぎた後は受け付けること、有効期限の後に前のリクエストが完了しても後のレスポンスを上書きしないこと、本文が異なる場合は422を返すことを検証する | `httptest`で、Storeをフェイクに差し替えて検証する |
| infra | 外部と送受信するデータの変換を検証する | DynamoDBは結合テストで検証する。LLMはSDKのクライアントを差し替えて検証する |
| API | 利用者の場面ごとに、リクエストからレスポンスと保存までが、[api.md](../../design/api.md)どおりに動作することを検証する | BDD（`backend/apitest/`）で検証する。godogで、日本語のGherkinのシナリオを実行する。DynamoDB Localは本物を使い、LLMは返す操作をシナリオで指定するフェイクにする |

## 場面ごとのルール

### テストを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| 準備、実行、検証（Arrange、Act、Assert）の順に書き、各ブロックの上に`// arrange`、`// act`、`// assert`のコメントを付ける（小文字、`//`の後に空白を1つ）。準備がない場合は`// arrange`は省く。テーブル駆動では、テーブルの上に`// arrange`、`t.Run`の中に`// act`と`// assert`を付ける。ケースごとの準備があるときは、`t.Run`の中にも`// arrange`を付ける | 必須 | 何を準備し、何を実行し、何を検証しているかを読みやすくする。`//`の後の空白はreviveの`comment-spacings`で検証する |
| 同じ処理を入力のみを変えて検証するときは、テーブル駆動にする | 必須 | ルールの追加が1行で済む |
| サブテストは、ほかのサブテストが残した状態に依存しない。キーやIDは、サブテストごとに生成する | 必須 | 1つのみを実行しても成功し、何を準備しているかがそのサブテストの中で読める |
| `t.Run`の名前は、「<条件>とき、<期待結果>」の形で日本語で書く（例：`clickに要素のインデックスがないとき、ErrInvalidActionを返す`） | 必須 | 失敗したときに、どの条件でどの結果が崩れたかが名前のみで分かる。形式が統一されると、漏れている条件にも気付きやすい |
| エラーは文言ではなく、`errors.Is`と`errors.As`で検証する | 必須 | 文言を変更しても、テストが失敗しない |
| テストのデータに、利用者の画面や実在の個人情報を使わない | 必須 | [設計のprivacy.md](../../design/privacy.md)に従う |

### APIのシナリオを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| シナリオは`backend/apitest/features/`に、機能ごとに1つの`.feature`で書く。キーワード（`Given`、`When`、`Then`など）は英語、ステップの文とシナリオの名前は日本語で書く | 必須 | 仕様として読める形式で残す。日本語のキーワードは、エディタの拡張機能でシンタックスハイライトが崩れる |
| シナリオは、[agent-workflow](../../design/agent-workflow/README.md)のステップとエッジケースか、[api.md](../../design/api.md)のルール（エラーの表、再送、上限）に対応させる | 必須 | 何を保証するためのシナリオかを、設計の文書でたどれる |
| ステータスと`type`を検証し、LLMを呼び出した回数も検証する | 必須 | 拒否すべきリクエストでLLMのコストが発生しないことを保証する |
| ステップの文は、既存の文を再利用する。新しい文を追加するときは、`scenario_test.go`に処理を追加する | 推奨 | 同じ意味の文が増えると、シナリオが読みにくくなる |

### 外部を差し替えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| フェイクは手動で書く。モックのライブラリは使わない | 必須 | インターフェースが小さいため、手動で書くほうが読みやすい |
| フェイクは、インターフェースの契約（条件付きの削除、競合のエラーなど）を本物と同じく満たす。値を保存するフェイクは、保存と取得でコピーを渡す | 必須 | 本物と違う振る舞いのフェイクでは、テストが成功しても本物で失敗する |
| 時刻とIDは、`Clock`と`IDGenerator`のフェイクで固定する | 必須 | 有効期限の判定などを、毎回同じ結果にする |
| 単体テストから、LLMとAWSを呼び出さない | 必須 | 高速かつ無料で、結果が変動しないようにする |

### CIで実行するとき

| ルール | 強さ | 理由 |
|---|---|---|
| すべてのPRで、単体テストを`-race`付きで実行する | 必須 | 並行処理の誤りを早く検出する |
| DynamoDBの結合テストは、単体テストと分けて実行できるようにし、CIでも実行する | 必須 | ホストでは高速な単体テストのみを実行できる |
| 評価はCIで自動では実行しない。プロンプトやモデルを変更したPRで、手動で実行する | 必須 | LLMのコストがかかる |

評価の実行方法は[llm.md](llm.md)に書く。

## 例

```go
// ✓ テーブル駆動で、「<条件>とき、<期待結果>」の名前を付け、arrange、act、assert を書く
func TestNewAction(t *testing.T) {
    // arrange
    target := 3
    tests := []struct {
        name   string
        typ    run.ActionType
        target *int
        want   error
    }{
        {"clickに要素のインデックスがあるとき、Actionを生成する", run.Click, &target, nil},
        {"clickに要素のインデックスがないとき、ErrInvalidActionを返す", run.Click, nil, run.ErrInvalidAction},
        {"backに要素のインデックスがあるとき、ErrInvalidActionを返す", run.Back, &target, run.ErrInvalidAction},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // act
            _, err := run.NewAction(run.ActionSpec{Type: tt.typ, Target: tt.target, Message: "説明"})

            // assert
            if !errors.Is(err, tt.want) {
                t.Fatalf("err = %v, want %v", err, tt.want)
            }
        })
    }
}
```

```go
// ✓ 手動で書いたフェイク
type fakeNavigator struct {
    decision run.Decision
    err      error
}

func (f *fakeNavigator) Decide(ctx context.Context, input run.NavigationInput) (run.Decision, error) {
    return f.decision, f.err
}
```

```go
// ✗ 単体テストから本物の LLM を呼んでいる。遅く、コストがかかり、結果が変動する
navigator := anthropic.NewNavigator(anthropic.Config{APIKey: os.Getenv("LLM_API_KEY")})

// ✗ 名前に期待結果がない。何を返せば正しいのかが分からない
t.Run("clickの要素のインデックス", func(t *testing.T) { ... })

// ✗ 文言でエラーを検証している
if err.Error() != "clickに要素のインデックスがない" { ... }
```
