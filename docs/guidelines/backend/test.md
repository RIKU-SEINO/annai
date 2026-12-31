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
| idempotency | 同じキーで保存した返答を返す、処理中は409、処理中の期限が過ぎたら受け付ける、期限の後に前のリクエストが終わっても後の返答を壊さない、本文が違えば422 | `httptest`。Storeをフェイクに差し替える |
| infra | 外部とのやり取りの変換 | DynamoDBは結合テスト。LLMはSDKのクライアントを差し替える |
| API | 利用者の場面ごとに、リクエストから返答と保存までが、[api.md](../../design/api.md)どおりに動くこと | BDD（`backend/apitest/`）。godogで、日本語のGherkinのシナリオを回す。DynamoDB Localは本物を使い、LLMはシナリオで返す操作を決めるフェイクにする |

## 場面ごとのルール

### テストを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| 準備、実行、確認（Arrange、Act、Assert）の順に書き、各まとまりの上に`// arrange`、`// act`、`// assert`のコメントを付ける（小文字、`//`の後に空白を1つ）。準備がなければ`// arrange`は省く。テーブル駆動では、テーブルの上に`// arrange`、`t.Run`の中に`// act`と`// assert`を付ける。ケースごとの準備があるときは、`t.Run`の中にも`// arrange`を付ける | 必須 | 何を準備し、何を実行し、何を確認しているかを読みやすくする。`//`の後の空白はreviveの`comment-spacings`で検証する |
| 同じ処理を入力だけ変えて確認するときは、テーブル駆動にする | 必須 | ルールの追加が1行で済む |
| サブテストは、ほかのサブテストが残した状態に頼らない。キーやIDは、サブテストごとに作る | 必須 | 1つだけ回しても通り、何を準備しているかがそのサブテストの中で読める |
| `t.Run`の名前は、「<条件>とき、<期待結果>」の形で日本語で書く（例：`clickに番号がないとき、ErrInvalidActionを返す`） | 必須 | 失敗したときに、どの条件でどの結果が崩れたかが名前だけで分かる。形が揃うと、抜けている条件にも気づきやすい |
| エラーは文言ではなく、`errors.Is`と`errors.As`で確認する | 必須 | 文言を変えても壊れない |
| テストのデータに、利用者の画面や実在の個人情報を使わない | 必須 | [設計のprivacy.md](../../design/privacy.md) |

### APIのシナリオを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| シナリオは`backend/apitest/features/`に、機能ごとに1つの`.feature`で書く。キーワード（`Given`、`When`、`Then`など）は英語、手順の文とシナリオの名前は日本語で書く | 必須 | 仕様として読める形で残す。日本語のキーワードは、エディタの拡張機能で色がずれる |
| シナリオは、[user-stories.md](../../design/user-stories.md)の場面か、[api.md](../../design/api.md)の決まり（エラーの表、再送、上限）に対応させる | 必須 | 何を守るためのシナリオかを、設計の文書でたどれる |
| ステータスと`type`を確かめ、LLMを呼んだ回数も確かめる | 必須 | 断るべきリクエストでLLMの費用がかからないことを守る |
| 手順の文は、既にある文を使い回す。新しい文を足すときは、`scenario_test.go`に処理を足す | 推奨 | 同じ意味の文が増えると、シナリオが読みにくくなる |

### 外部を差し替えるとき

| ルール | 強さ | 理由 |
|---|---|---|
| フェイクは手で書く。モックのライブラリは使わない | 必須 | インターフェースが小さいので、手で書くほうが読みやすい |
| フェイクは、インターフェースの約束（条件付きの削除、競合のエラーなど）を本物と同じに守る。値を保存するフェイクは、保存と取り出しでコピーを渡す | 必須 | 本物と違う振る舞いのフェイクでは、テストが通っても本物で壊れる |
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
        {"clickに番号があるとき、Actionを作れる", run.Click, &target, nil},
        {"clickに番号がないとき、ErrInvalidActionを返す", run.Click, nil, run.ErrInvalidAction},
        {"backに番号があるとき、ErrInvalidActionを返す", run.Back, &target, run.ErrInvalidAction},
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
navigator := anthropic.NewNavigator(anthropic.Config{APIKey: os.Getenv("LLM_API_KEY")})

// ✗ 名前に期待結果がない。何が返れば正しいのかが分からない
t.Run("clickの番号", func(t *testing.T) { ... })

// ✗ 文言でエラーを確認している
if err.Error() != "clickに番号がない" { ... }
```
