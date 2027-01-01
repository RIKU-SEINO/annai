# コードの構成

変更の影響範囲を狭く保ち、LLMや保存先を替えても中心のルールを守れるように、コードを4つの層に分ける。

## 原則

1. **依存は内側（domain）に向ける**：domainは、ほかの層も外部のライブラリも知らない
2. **外部連携は、domainのインターフェース越しにする**：repository、LLM、時計などが該当する。infraはdomainと仕組みのパッケージにのみ依存する
3. **判断はdomainに集める**：handlerは変換、usecaseは順番、infraは外部連携のみを行う

## 全体像

### 層と依存の向き

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: 依存はすべて内側のdomainに向き、infraもdomainのインターフェースを実装する側であることを示す
%% 読み手: annaiのバックエンドを実装する開発者
flowchart LR
  CMD["cmd（初期化と依存の注入）"]
  H["handler（変換）"]
  U["usecase（順番）"]
  I["infra（外部連携）"]
  D["domain（ルールとインターフェース）"]
  CMD -->|生成して渡す| H
  CMD -->|生成して渡す| U
  CMD -->|生成して渡す| I
  H -.->|型のみを使う| D
  H -->|呼び出す| U
  U -->|使う| D
  I -->|インターフェースを実装する| D
  style D fill:#FEFCE8,stroke:#FACC15
  linkStyle 0,1,2 stroke:#999
  linkStyle 3 stroke:#999
  linkStyle 5,6 stroke:#28253D,stroke-width:2px
```

| 層 | 役割 | 依存してよいもの |
|---|---|---|
| domain | 目的を達成するまでの進捗（Run）と、そのルールを表す。外部連携のインターフェースを定義する | 標準ライブラリのみ |
| usecase | Runの開始や継続などの処理の順番を制御する | domain、`logctx` |
| handler | HTTPのエンドポイントを実装する。生成した型とdomainの型を変換し、usecaseを呼び出す | usecase、domain（型のみ）、仕組みのパッケージ、生成したコード |
| infra | DynamoDB、LLMなど、外部連携を実装する | domain、仕組みのパッケージ、外部のSDK |
| 仕組みのパッケージ（`idempotency`、`logctx`、`config`） | domainのルールではない仕組みを実装する。再送の処理、ログに付与する値、設定の読み込みを担当する | 標準ライブラリ、`github.com/google/uuid`、ほかの仕組みのパッケージ |
| cmd | エントリポイントを実装する。設定を読み込み、依存を注入して起動する | すべて |

### ディレクトリ

```
backend/
  go.mod
  cmd/
    api/                main.go。起動と依存の注入
    localdb/            開発用のDynamoDB Localにテーブルを作成する
  apitest/              APIのBDDのシナリオ（test.md）
  internal/
    config/             設定を読み込む（環境変数から構造体へ）
    idempotency/        再送の処理。Store（インターフェース）とミドルウェア
    logctx/             contextに格納してログに付与する値（run_id、request_id）
    domain/
      run/              Run（集約）、Step、Action、Answer、Page、Decision、Repository、Navigator、IDGenerator
    usecase/            処理の順番と、使う部品のインターフェース（Clock）
    handler/            HTTPのエンドポイント
      oapi/             TypeSpecから生成したコード（手動で編集しない）
    infra/
      dynamodb/         run.Repository と idempotency.Store の実装
      llm/              LLM Gatewayの役割。どのLLMでも使う部分（プロンプト、返答のスキーマと解析、エラーの型、Stub）
        prompts/        プロンプトの文と変更記録（llm.md）
        anthropic/      Claude APIで run.Navigator を実装する。LLMを追加するときは、同じ構成で gemini/ などを追加する
      system/           usecase.Clock と run.IDGenerator の実装
```

TypeSpecの定義は、リポジトリの直下の`api/`に置く（[api.md](../api.md)）。`handler/oapi`と、`infra/llm`が使うJSON Schemaは、`api/generated/`から生成する。

## 場面ごとのルール

### 新しい処理を追加するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つの処理を、usecaseの1つのメソッドにする | 必須 | 処理のエントリポイントを1か所にする |
| usecaseは、domainの部品を順に呼ぶことに限定する | 必須 | ルールがusecaseに散らばらないようにする |
| ルール（例：画面にない要素のインデックスは受け付けない）は、domainのメソッドに書く | 必須 | ルールを1か所で適用し、単体でテストできるようにする |
| 1つの集約に収まらないルールは、domainの関数（domain service）にする。集約が1つの間は作成しない | 推奨 | entityに置くと不自然な判断を、usecaseに漏らさない |
| domainの型に、JSONのタグを付けない | 必須 | 外部とのデータの形式と、domainを分離する |

### 外部のサービスを追加するとき

| ルール | 強さ | 理由 |
|---|---|---|
| インターフェースをdomainに置き、実装をinfraに置く。domainのルールではない仕組みのインターフェースは、その仕組みのパッケージに置く | 必須 | 内側の層が外部に依存せずに済む |
| SDKの型を、infraのパッケージの外に公開しない | 必須 | 外部を替えても、影響をinfraに限定する |
| infraに状態を保持させない。保存はrepositoryの実装のみが担当する | 必須 | コンポーネントを差し替えやすくする |
| SDKのエラーは、domainのエラーに変換して返す | 必須 | 外側の層が、SDKに依存せずにエラーを識別できる（[errors.md](errors.md)） |
| `infra/llm`は、ほかのinfraを使わず、状態を保持しない | 必須 | 別のサービス（LLM Gateway）へそのまま切り出せるようにする（[設計のbackend/README.md](../../design/backend/README.md)） |
| 有効期限の判定に使う時刻とIDは、`Clock`と`IDGenerator`として注入する。コンポーネントの中で`time.Now()`を呼び出さない。経過時間の計測のみであれば`time.Since`でよい | 必須 | テストで値を固定できるようにする |

### HTTPのエンドポイントを追加するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 生成したインターフェースを実装し、型を変換してusecaseを呼び出すことに限定する | 必須 | 判断がhandlerに漏れないようにする |
| domainの型は使ってよいが、domainのメソッドで判断しない。`depguard`では検証できないため、レビューで確認する | 必須 | 同じ構造の型を重複して定義せずに済み、判断はdomainに残る |
| エラーは、handlerでHTTPのレスポンスに変換する | 必須 | 変換を1か所にする（[errors.md](errors.md)） |

### 依存を注入するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 各コンポーネントは`New...`で生成し、依存を引数で受け取る | 必須 | 依存が見えるようにする |
| DIのライブラリは使わず、`cmd/api`で依存を注入する | 必須 | 依存の注入を1か所で読めるようにする |
| `cmd`には判断や処理を書かない | 必須 | 依存の注入以外の処理が混入しないようにする |

### パッケージを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| `internal/`の下に置く | 必須 | モジュールの外部から使わせない |
| `util`や`common`のような、用途を限定しないパッケージを作らない | 必須 | 配置先の迷いと依存の複雑化を防ぐ |
| 依存の向きは、golangci-lintの`depguard`で検証する | 必須 | 人の注意に頼らない |
| domainのルールではない仕組み（再送の処理など）は、専用のパッケージに置き、インターフェースもそこに置く。仕組みのパッケージは、domainにもほかの層にも依存させない | 必須 | domainにHTTPの事情を持ち込まない。仕組みのパッケージごと、ほかのサービスに移植できる |
| 仕組みのパッケージは、失敗の種類を返し、レスポンスの本文（problem+json）は書き込まない。書き込む関数はhandlerから受け取る（例：`idempotency.Options.WriteError`） | 必須 | 利用者に表示する文とレスポンスの形式を、handlerの1か所にまとめる |
| 集約に特有でないコンポーネント（`Clock`など）のインターフェースは、domainに置かず、使う側（usecase）に置く。集約の値を生成するコンポーネント（`run.ID`を生成する`IDGenerator`など）は、その集約のパッケージに置く | 推奨 | domainに、ルールと関係のないものを含めない。infraは、usecaseをimportしなくてもメソッドのシグネチャを合わせれば実装でき、依存の向きを守れる |

### ファイルを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つのファイルには、中心になる型と、それのみに使う型やメソッドをまとめて置く（例：`step.go`に`Step`と`StepResult`） | 必須 | 数行のファイルを増やさず、関係するものを1か所で読めるようにする |
| ファイル名は、中心になる型の名前をsnake_caseにする | 必須 | どこに何があるかを、ファイル名で探せる |
| 複数の中心の型から使う型は、その型を生成する側（意味を決める側）のファイルに置く。どれにも該当しなければ、専用のファイルにする（例：`Decision`は`Navigator`が返すため`navigator.go`） | 必須 | 配置先を「何を中に保持するか」で迷わない |
| ドメインのエラーは`errors.go`にまとめる | 必須 | エラーの一覧を1か所で見られる |
| テストは同じ名前の`_test.go`にする（例：`run_test.go`）。パッケージ全体を通して検証するテストは、パッケージの名前か役割の名前にする（例：`router_test.go`、`dynamodb_test.go`） | 必須 | テストと実装の対応が分かる |

### 型を作るとき

正しくない値は、生成できないようにする。生成できた値は、正しいものとして扱い、使うたびに再検証しない。

| ルール | 強さ | 理由 |
|---|---|---|
| 不変条件のあるentityと値オブジェクト（`Run`、`Action`など）は`New...`で生成し、検証の結果を`error`で返す | 必須 | 正しくない値が生成されないようにする |
| 不変条件のある型のフィールドは小文字にし、外部から直接生成したり変更したりさせない | 必須 | コンストラクタを経由せずに生成できないようにする |
| ルールのないdomainの値（`Decision`、`NavigationInput`）は、フィールドを大文字にしてよい。ただし、中に格納する値は検証済みの型（`Action`、`Page`など）にする | 必須 | ルールのない値にまでコンストラクタを求めない。ルールは中の型が保証する。層をまたぐ型（HTTP、DynamoDB）と混同されるため、DTOとは呼ばない |
| ゼロ値（`Action{}`など）を、正しい値として使わない。ただし、値がないことを表すゼロ値は使ってよい。構造体の場合は`IsZero`を付け（`time.Time`と同じ）、型のコメントにゼロ値の意味を書く（例：`Answer`のゼロ値は回答がないことを表す。文字列の列挙の`StepResult`では、空は結果をまだ受信していないことを表す） | 必須 | Goでは誰でもゼロ値を生成できるため、正しい値の意味を与えると検証をすり抜ける。値がないことを表すのみであれば、検証をすり抜けても問題ない |
| LLMの返答も、DynamoDBから読み込んだ値も、生成するときと同じコンストラクタで検証する。検証を省く読み込み用の関数は作らない | 必須 | 外部から受け取った値を信頼しない。バイパスを作らない。ルールを厳しくしても、Runは有効期限で削除されるため、古いデータを読み込めない時間は短い |
| 生成コードは、JSONの型しか検証しない（必須と列挙と長さは検証しない）。そのため、必須と列挙もdomainのコンストラクタで検証する。コンストラクタでは、そのもののみで決まること（例：`click`に要素のインデックスがある）を検証する。状態に関わること（例：画面にない要素のインデックス）はメソッドで検証する | 必須 | 検証する場所を層ごとに1つにする。コンストラクタが外部に依存しない |
| 検証に失敗した場合は、domainのエラー（`ErrInvalidAction`など）を返す | 必須 | handlerやinfraが`errors.Is`で識別できる |
| `Page`のコンストラクタは、URLのクエリとフラグメントを除いてから保持する | 必須 | クライアントが除去し忘れても、サーバーに残さない（[設計のprivacy.md](../../design/privacy.md)） |

### 外部と送受信する型を作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 外部と送受信する型（HTTPの生成コード、DynamoDBの項目、LLMの返答）は、その層のパッケージに置き、外に公開しない | 必須 | domainの型に、JSONやDynamoDBのタグを付けずに済む |
| 外部の型とdomainの型の変換は、その層に`toDomain<型>`（外→domain）と`from<型>`（domain→外）で書き、変換を使うファイル（handlerの場合は`server.go`、repositoryの場合は`run_repository.go`）に置く | 必須 | 名前で探せ、使う処理と一緒に読める |
| 外部の型からdomainへの変換は、必ずコンストラクタを経由し、失敗はエラーで返す | 必須 | 外部から受け取った値を信頼しない（上の「型を作るとき」） |
| DAOという層は作らない。repositoryの実装（`infra/dynamodb`）が、項目の構造体との変換と読み書きを担当する | 必須 | 層を増やさない。repositoryのインターフェースのみで差し替えられる |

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

### usecase：順番のみを制御する

```go
// internal/usecase

// ContinueRun は、前のステップの結果と回答と新しい画面から、次の操作を返す。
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
// ✗ 画面にない要素のインデックスの検証を usecase に書いている。domain の AddStep に任せる
if action.Target() >= len(page.Elements) {
    return run.Action{}, errors.New("target not on page")
}
```
