# コードの構成

変更の影響を狭く保ち、LLMや保存先を替えても中心のルールを守れるように、コードを4つの層に分ける。

## 原則

1. **依存は内側（domain）に向ける**：domainは、ほかの層も外部のライブラリも知らない
2. **外部連携は、domainのインターフェース越しにする**：repository、LLM、時計など。infraはdomainと仕組みのパッケージにだけ依存する
3. **判断はdomainに集める**：handlerは変換、usecaseは順番、infraは外部連携だけをする

## 全体像

### 層と依存の向き

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: 依存はすべて内側のdomainに向き、infraもdomainのインターフェースを実装する側であることを示す
%% 読み手: annaiのバックエンドを書く人
flowchart LR
  CMD["cmd（初期化と依存の注入）"]
  H["handler（変換）"]
  U["usecase（順番）"]
  I["infra（外部連携）"]
  D["domain（ルールとインターフェース）"]
  CMD -->|作って渡す| H
  CMD -->|作って渡す| U
  CMD -->|作って渡す| I
  H -.->|型だけ使う| D
  H -->|呼ぶ| U
  U -->|使う| D
  I -->|インターフェースを実装| D
  style D fill:#FEFCE8,stroke:#FACC15
  linkStyle 0,1,2 stroke:#999
  linkStyle 3 stroke:#999
  linkStyle 5,6 stroke:#28253D,stroke-width:2px
```

| 層 | 役割 | 依存してよいもの |
|---|---|---|
| domain | 目的を果たすまでの進み具合（Run）と、そのルール。外部連携のインターフェース | 標準ライブラリだけ |
| usecase | Runを開始する、続ける、などの処理の順番 | domain、`logctx` |
| handler | HTTPのエンドポイント。生成した型とdomainの型を変換し、usecaseを呼ぶ | usecase、domain（型だけ）、仕組みのパッケージ、生成したコード |
| infra | DynamoDB、LLMなど、外部連携の実装 | domain、仕組みのパッケージ、外部のSDK |
| 仕組みのパッケージ（`idempotency`、`logctx`、`config`） | domainのルールではない仕組み。再送の扱い、ログに載せる値、設定の読み込み | 標準ライブラリ、`github.com/google/uuid`、ほかの仕組みのパッケージ |
| cmd | エントリポイント。設定を読み、依存を注入して起動する | すべて |

### ディレクトリ

```
backend/
  go.mod
  cmd/
    api/                main.go。起動と依存の注入
    localdb/            手元のDynamoDB Localにテーブルを作る
  apitest/              APIのBDDのシナリオ（test.md）
  internal/
    config/             設定を読む（環境変数から構造体へ）
    idempotency/        再送の扱い。Store（インターフェース）とミドルウェア
    logctx/             contextに載せてログに付ける値（run_id、request_id）
    domain/
      run/              Run（集約）、Step、Action、Answer、Page、Decision、Repository、Navigator、IDGenerator
    usecase/            処理の順番と、使う部品のインターフェース（Clock）
    handler/            HTTPのエンドポイント
      oapi/             TypeSpecから生成したコード（手で直さない）
    infra/
      dynamodb/         run.Repository と idempotency.Store の実装
      llm/              LLM Gatewayの役割。どのLLMでも使う部分（プロンプト、返答の形と読み取り、エラーの型、Stub）
        prompts/        プロンプトの文と変更記録（llm.md）
        anthropic/      Claude APIで run.Navigator を実装する。LLMを足すときは、同じ形で gemini/ などを並べる
      system/           usecase.Clock と run.IDGenerator の実装
```

TypeSpecの定義は、リポジトリの直下の`api/`に置く（[api.md](../api.md)）。`handler/oapi`と、`infra/llm`が使うJSON Schemaは、`api/generated/`から生成する。

## 場面ごとのルール

### 新しい処理を足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つの処理を、usecaseの1つのメソッドにする | 必須 | 処理のエントリポイントを1か所にする |
| usecaseは、domainの部品を順に呼ぶだけにする | 必須 | ルールがusecaseに散らばらないようにする |
| ルール（例：画面にない番号は受け付けない）は、domainのメソッドに書く | 必須 | ルールを1か所で守り、単体でテストできるようにする |
| 1つの集約に収まらないルールは、domainの関数（domain service）にする。集約が1つのうちは作らない | 推奨 | entityに置くと不自然な判断を、usecaseに漏らさない |
| domainの型に、JSONのタグを付けない | 必須 | 外とのやり取りの形と、domainを切り離す |

### 外部のサービスを足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| インターフェースをdomainに置き、実装をinfraに置く。domainのルールではない仕組みのインターフェースは、その仕組みのパッケージに置く | 必須 | 内側が外部を知らずに済む |
| SDKの型を、infraのパッケージの外に出さない | 必須 | 外部を替えても、影響をinfraだけにする |
| infraに状態を持たせない。保存はrepositoryの実装だけがする | 必須 | 部品を差し替えやすくする |
| SDKのエラーは、domainのエラーに変えて返す | 必須 | 外側の層が、SDKを知らずにエラーを見分けられる（[errors.md](errors.md)） |
| `infra/llm`は、ほかのinfraを使わず、状態を持たない | 必須 | 別のサービス（LLM Gateway）へそのまま切り出せるようにする（[設計のbackend/README.md](../../design/backend/README.md)） |
| 期限の判定に使う時刻とIDは、`Clock`と`IDGenerator`として注入する。部品の中で`time.Now()`を呼ばない。かかった時間を測るだけなら`time.Since`でよい | 必須 | テストで値を固定できるようにする |

### HTTPのエンドポイントを足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 生成したインターフェースを実装し、型を変換してusecaseを呼ぶだけにする | 必須 | 判断がhandlerに漏れないようにする |
| domainの型は使ってよいが、domainのメソッドで判断しない。`depguard`では検証できないので、レビューで見る | 必須 | 同じ形の型を二重に持たずに済み、判断はdomainに残る |
| エラーは、handlerでHTTPの返答に変える | 必須 | 変換を1か所にする（[errors.md](errors.md)） |

### 依存を注入するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 各部品は`New...`で作り、依存を引数で受け取る | 必須 | 依存が見えるようにする |
| DIのライブラリは使わず、`cmd/api`で依存を注入する | 必須 | 依存の注入を1か所で読めるようにする |
| `cmd`には判断や処理を書かない | 必須 | 依存の注入以外が紛れ込まないようにする |

### パッケージを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| `internal/`の下に置く | 必須 | 外から使わせない |
| `util`や`common`のような、何でも入るパッケージを作らない | 必須 | 置き場所の迷いと依存の絡まりを防ぐ |
| 依存の向きは、golangci-lintの`depguard`で検証する | 必須 | 人の注意に頼らない |
| domainのルールではない仕組み（再送の扱いなど）は、専用のパッケージに置き、インターフェースもそこに置く。仕組みのパッケージは、domainにもほかの層にも依存させない | 必須 | domainにHTTPの都合を入れない。仕組みごと、ほかのサービスに持っていける |
| 仕組みのパッケージは、失敗の種類を返し、返答の本文（problem+json）は書かない。書き方はhandlerから受け取る（例：`idempotency.Options.WriteError`） | 必須 | 利用者に見せる文と返答の形を、handlerの1か所にまとめる |
| 集約に特有でない部品（`Clock`など）のインターフェースは、domainに置かず、使う側（usecase）に置く。集約の値を作る部品（`run.ID`を作る`IDGenerator`など）は、その集約のパッケージに置く | 推奨 | domainに、ルールと関係のないものを入れない。infraは、usecaseをimportしなくてもメソッドの形を合わせれば実装でき、依存の向きを守れる |

### ファイルを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つのファイルには、中心になる型と、それにだけ使う型やメソッドをまとめて置く（例：`step.go`に`Step`と`StepResult`） | 必須 | 数行のファイルを増やさず、関係するものを1か所で読めるようにする |
| ファイル名は、中心になる型の名前をsnake_caseにする | 必須 | どこに何があるかを、ファイル名で探せる |
| 複数の中心の型から使う型は、その型を作る側（意味を決める側）のファイルに置く。どれにも当たらなければ、専用のファイルにする（例：`Decision`は`Navigator`が返すので`navigator.go`） | 必須 | 置き場所を「何を中に持つか」で迷わない |
| ドメインのエラーは`errors.go`にまとめる | 必須 | エラーの一覧を1か所で見られる |
| テストは同じ名前の`_test.go`にする（例：`run_test.go`）。パッケージ全体を通して確かめるテストは、パッケージの名前か役割の名前にする（例：`router_test.go`、`dynamodb_test.go`） | 必須 | 対応が分かる |

### 型を作るとき

正しくない値は、作れないようにする。作れた値は、正しいものとして扱い、使うたびに再検証しない。

| ルール | 強さ | 理由 |
|---|---|---|
| 不変条件を持つentityと値オブジェクト（`Run`、`Action`など）は`New...`で作り、検証の結果を`error`で返す | 必須 | 正しくない値が生成されないようにする |
| 不変条件を持つ型のフィールドは小文字にし、外から直接作ったり書き換えたりさせない | 必須 | コンストラクタを通らずに作れないようにする |
| ルールを持たないdomainの値（`Decision`、`NavigationInput`）は、フィールドを大文字にしてよい。ただし、中に入れる値は検証済みの型（`Action`、`Page`など）にする | 必須 | ルールのない値にまでコンストラクタを求めない。ルールは中の型が守る。層をまたぐ型（HTTP、DynamoDB）と混ざるので、DTOとは呼ばない |
| ゼロ値（`Action{}`など）を、正しい値として使わない。ただし、値がないことを表すゼロ値は使ってよい。構造体なら`IsZero`を付け（`time.Time`と同じ）、型のコメントにゼロ値の意味を書く（例：`Answer`のゼロ値は答えがない。文字列の列挙の`StepResult`では、空は結果がまだ届いていない） | 必須 | Goでは誰でもゼロ値を作れるので、正しい値の意味を持たせると検証をすり抜ける。「ない」を表すだけなら、すり抜けても困らない |
| LLMの返答も、DynamoDBから読んだ値も、作るときと同じコンストラクタに通す。検証を省く読み込み用の関数は作らない | 必須 | 外から来た値を信じない。バイパスを作らない。ルールを厳しくしても、Runは期限で消えるので、古いデータが読めない時間は短い |
| 生成コードは、JSONの型しか検証しない（必須と列挙と長さは検証しない）。そのため、必須と列挙もdomainのコンストラクタで検証する。コンストラクタでは、そのものだけで決まること（例：`click`に番号がある）を検証する。状態に関わること（例：画面にない番号）はメソッドで検証する | 必須 | 検証する場所を層ごとに1つにする。コンストラクタが外部に依存しない |
| 検証に失敗したら、domainのエラー（`ErrInvalidAction`など）を返す | 必須 | handlerやinfraが`errors.Is`で見分けられる |
| `Page`のコンストラクタは、URLのクエリとフラグメントを除いてから持つ | 必須 | クライアントが除き忘れても、サーバーに残さない（[設計のprivacy.md](../../design/privacy.md)） |

### 外とのやり取りの型を作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 外とやり取りする型（HTTPの生成コード、DynamoDBの項目、LLMの返答）は、その層のパッケージに置き、外に出さない | 必須 | domainの型に、JSONやDynamoDBのタグを付けずに済む |
| 外の型とdomainの型の変換は、その層に`toDomain<型>`（外→domain）と`from<型>`（domain→外）で書き、変換を使うファイル（handlerなら`server.go`、repositoryなら`run_repository.go`）に置く | 必須 | 名前で探せ、使う処理と一緒に読める |
| 外の型からdomainへの変換は、必ずコンストラクタを通し、失敗はエラーで返す | 必須 | 外から来た値を信じない（上の「型を作るとき」） |
| DAOという層は作らない。repositoryの実装（`infra/dynamodb`）が、項目の構造体との変換と読み書きを担当する | 必須 | 層を増やさない。repositoryのインターフェースだけで差し替えられる |

## 例

### domain：コンストラクタで検証する

```go
// action.go

// NewAction は、操作の種類ごとのルールを検証して、spec の Action を生成する。
func NewAction(spec ActionSpec) (Action, error) {
    switch spec.Type {
    case Click, Input:
        if spec.Target == nil {
            return Action{}, fmt.Errorf("%s without target: %w", spec.Type, ErrInvalidAction)
        }
    case Request:
        if spec.Label != "" {
            return Action{}, fmt.Errorf("%s with label: %w", spec.Type, ErrInvalidAction)
        }
    case Back, Ask, Finish, Unable:
        if spec.Target != nil {
            return Action{}, fmt.Errorf("%s with target: %w", spec.Type, ErrInvalidAction)
        }
        if spec.Label != "" {
            return Action{}, fmt.Errorf("%s with label: %w", spec.Type, ErrInvalidAction)
        }
    default:
        return Action{}, fmt.Errorf("unknown action type: %w", ErrInvalidAction)
    }
    // ...
}
```

### usecase：順番だけ

```go
// internal/usecase

// ContinueRun は、前の手順の結果と答えと新しい画面から、次の操作を返す。
func (s *RunService) ContinueRun(ctx context.Context, id run.ID, result run.StepResult, answer run.Answer, page run.Page) (run.Action, error) {
    r, err := s.runRepository.Get(ctx, id)
    if err != nil {
        return run.Action{}, fmt.Errorf("get run: %w", err)
    }
    if err := r.RecordResult(result, answer); err != nil {
        return run.Action{}, fmt.Errorf("record result: %w", err)
    }
    decision, err := s.navigator.Decide(ctx, r.NavigationInput(page))
    if err != nil {
        return run.Action{}, fmt.Errorf("decide next action: %w", err)
    }
    if err := r.AddStep(page, decision, s.clock.Now()); err != nil {
        return run.Action{}, fmt.Errorf("add step: %w", err)
    }
    if err := s.runRepository.Save(ctx, r); err != nil {
        return run.Action{}, fmt.Errorf("save run: %w", err)
    }
    return decision.Action, nil
}
```

避ける例：usecaseの中でルールを書く。

```go
// ✗ 画面にない番号の確認を usecase に書いている。domain の AddStep に任せる
if action.Target() >= len(page.Elements) {
    return run.Action{}, errors.New("target not on page")
}
```
