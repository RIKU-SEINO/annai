# コードの構成

拡張機能でも埋め込み部品でも同じcoreが動き、画面の読み取りをpage-agentから自作に替えても中心のルールが変わらないように、coreを3つの層に分ける。差し替えが決まっている外部（画面の読み取り、保存先）の境界だけを厳しくし、ほかはTypeScriptの普通の書き方に寄せる。

## 原則

1. **依存はmodelに向ける**：modelは、uiもadapterもブラウザのAPIも知らない
2. **外部とのやり取りは、modelのインターフェース越しにする**：画面の読み取り、API、DOMの操作、保存先
3. **coreの外に見せるのは`createAnnai`だけ**：動かす側は、これに依存を渡して起動する

## 全体像

### 層と依存の向き

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: coreは3つの層に分け、依存はmodelに向き、拡張機能はcoreのcreateAnnaiだけを呼ぶことを示す
%% 読み手: annaiのフロントエンドを書く人
flowchart LR
  APP["apps/extension（SessionStoreの実装）"]
  subgraph CORE["packages/core"]
    IDX["index.ts（createAnnai、依存の注入）"]
    UI["ui（Preact）"]
    A["adapter（page-agent、API、DOM）"]
    M["model（型、ルール、順番、インターフェース）"]
  end
  APP -->|呼ぶ| IDX
  APP -.->|SessionStoreを実装| M
  IDX -->|作って渡す| UI
  IDX -->|作って渡す| A
  UI -->|使う| M
  A -->|インターフェースを実装| M
```

| 層 | 役割 | 依存してよいもの |
|---|---|---|
| model | 型、ルール、Runを進める順番（`RunController`）。外部とのやり取りのインターフェース（`PageReader`、`RunApi`、`ActionExecutor`、`SessionStore`） | `api-types`（型だけ） |
| adapter | page-agent、API、DOMの操作の実装。外から来た値を検証して、modelの型にする | model、`api-types`、外部のライブラリ |
| ui | Preactのコンポーネント。modelを呼び、状態を表示する | model、Preact |
| `index.ts` | `createAnnai`。依存を注入して起動する | すべて |

`apps/`（拡張機能、埋め込み部品）は、`createAnnai`を呼び、`SessionStore`の実装を渡すことだけをする。

### ディレクトリ

```
frontend/
  package.json            スクリプト
  pnpm-workspace.yaml
  biome.json
  tsconfig.base.json
  packages/
    core/
      src/
        api-types/        api/generated/openapi.yaml から生成した型（手で直さない）
        model/            Action、SendablePage、RunState、RunController、インターフェース
        adapter/
          page-agent/     PageReader の実装。入力欄の値を、文字列にする前に除く
          api/            RunApi の実装（openapi-fetch、Valibot）
          dom/            ActionExecutor の実装（押す、入力する、戻る）
        ui/               パネル、ハイライト
        index.ts          createAnnai
  apps/
    extension/            WXT
      entrypoints/        content script と background script
      src/                SessionStore の実装（chrome.storage.session）
    widget/               埋め込み部品。後で作る
```

## 場面ごとのルール

### 新しい処理を足すとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つの処理を、`RunController`の1つのメソッドにする | 必須 | 処理のエントリポイントを1か所にする |
| ルール（例：知らない`type`は`target`のない`request`として扱う）は、modelの関数に書く | 必須 | Preactやブラウザなしで、単体でテストできるようにする |
| uiに判断を書かない。modelが決めた状態を表示するだけにする | 必須 | 判断を1か所に集める |

### 外部を扱うとき

| ルール | 強さ | 理由 |
|---|---|---|
| インターフェースをmodelに置き、実装をadapterに置く | 必須 | modelが外部を知らずに済む |
| page-agentを`import`するのは`adapter/page-agent`だけにする | 必須 | 自作の読み取りに替えるとき、影響を1か所にする |
| `PageReader`の実装は、annai自身のUI（Shadow Rootの中）を読み取りの対象から除く | 必須 | page-agentは開いたShadow DOMの中も読むので、除かないと自分のパネルがLLMに送られ、番号も付く |
| `SendablePage`の`format`には、読み取りの実装とそのバージョンを入れる（例：`page-agent/1`）。取り込んだ処理を変えたら上げる | 必須 | サーバーが、どの読み取り方の結果かを記録できる |
| openapi-fetchを`import`するのは`adapter/api`だけにする。生成した型（`api-types`）は、どの層からも型として使ってよい | 必須 | 通信の方法を替えても、影響を1か所にする。同じ形の型を2重に持たない |
| coreから`chrome.*`や`localStorage`を呼ばない。必要なものは`apps/`から渡す | 必須 | 埋め込み部品でも同じcoreを動かす |
| 時刻とIDは、引数か注入で受け取る。modelの中で`Date.now()`や`crypto.randomUUID()`を呼ばない | 必須 | テストで値を固定できるようにする |
| `Idempotency-Key`は、modelが注入されたIDを作る関数で、1回の送信ごとに作る。成功するまで同じキーを持ち、送り直すときに使う | 必須 | 再送で操作が二重にならない（[設計のapi.md](../../design/api.md)） |

### 依存を注入するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 依存は`createAnnai`の中で手で組み立てる。DIのライブラリは使わない | 必須 | 組み立てを1か所で読めるようにする |
| APIのURLなどの設定も、`createAnnai`の引数で受け取る。coreの中で`import.meta.env`を読まない | 必須 | 動かす側ごとに設定を変えられる |
| 通信の関数（`fetch`と同じ形）を`createAnnai`の引数で受け取り、openapi-fetchに渡す。拡張機能では背景のスクリプトを通して送る関数を渡す | 必須 | content scriptからの通信はページのオリジンでCORSがかかる（[設計](../../design/frontend/README.md)） |
| フロントエンドに、LLMやLangfuseのキーを置かない | 必須 | キーはサーバーだけで読む |

### パッケージとファイルを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 層の依存の向きは、lintで検証する。Biomeの`noRestrictedImports`で書けなければ、dependency-cruiserを使う | 必須 | 人の注意に頼らない |
| `packages/core`の`package.json`の`exports`で、`index.ts`だけを公開する | 必須 | `apps/`からcoreの中身を`import`できないようにする |
| `utils`や`common`のような、何でも入るフォルダを作らない | 必須 | 置き場所の迷いと依存の絡まりを防ぐ |
| 1つのファイルには、関係する型と関数をまとめて置く。コンポーネントは1つのファイルに1つにする | 推奨 | TypeScriptの普通の書き方に合わせる |
| テストは同じ名前の`.test.ts`にする（例：`action.test.ts`） | 必須 | 対応が分かる |

### 型を作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| APIとやり取りする型（`Action`など）は、生成した型をそのまま使い、modelで同じ形の型を作り直さない | 必須 | 2重に持つと、TypeSpecを変えたときにずれる |
| 外から来た値（APIの返答、保存したデータ、拡張機能の中のメッセージ）は、adapterでValibotで検証してから渡す | 必須 | 外から来た値を信じない |
| APIの返答のスキーマには、知らない`type`の受け皿を置き、`message`があれば`target`のない`request`として扱う | 必須 | サーバーを先に更新しても、古いクライアントが止まらない（[設計のapi.md](../../design/api.md)） |
| 検証済みであることが要る型（`SendablePage`）はブランド型にし、作る関数を1つにする | 必須 | 入力欄の値を除き忘れた画面を、型の誤りにする |
| 入力欄の値は、`PageReader`の実装が除いて返す。modelの`toSendablePage`は、実装によらない仕上げ（URLのクエリとフラグメントを除く、パスワード欄が残っていないかを確認する）をして、`SendablePage`を作る。パスワード欄が残っていたら、送らずに`throw`する | 必須 | 値は文字列になる前にしか安全に除けないので、読み取りの実装ごとに要る。仕上げは、どの実装でも同じ処理を通す |
| modelの型は`readonly`にする | 推奨 | 作った後に書き換えない |

## 例

```ts
// model/sendable-page.ts

declare const sendable: unique symbol;

// SendablePage は、入力欄の値を除いた画面。toSendablePage でしか作れない
export type SendablePage = Readonly<{ url: string; title: string; format: string; content: string }> & {
  readonly [sendable]: true;
};
```

```ts
// adapter/api/action-schema.ts

// API の返答を検証する。検証した値は、生成した型の Action として使う
const KnownActionSchema = v.variant("type", [
  v.object({ type: v.literal("click"), target: v.number(), label: v.string(), message: v.string() }),
  v.object({ type: v.literal("finish"), message: v.string() }),
  // ...
]);

// 知らない type は、target のない request として扱う（設計の api.md）
const UnknownActionSchema = v.pipe(
  v.object({ type: v.string(), message: v.string() }),
  v.transform(({ message }) => ({ type: "request" as const, message })),
);

const ActionSchema = v.union([KnownActionSchema, UnknownActionSchema]);

// ✗ 検証せずに、生成した型として扱っている
const action = (await res.json()) as components["schemas"]["Action"];
```

```ts
// ✗ model の中で chrome.* を呼んでいる。埋め込み部品で動かない
await chrome.storage.session.set({ runId });
```
