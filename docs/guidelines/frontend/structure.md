# コードの構成

拡張機能と埋め込み部品のいずれでも同じcoreが動き、画面の取得をpage-agentから自作の実装に替えても中心のルールが変わらないように、coreを3つの層に分ける。差し替えが決まっている外部（画面の取得、保存先）の境界のみを厳密にし、ほかはTypeScriptの標準的な書き方に合わせる。

## 原則

1. **依存はmodelに向ける**：modelは、uiにもadapterにもブラウザのAPIにも依存しない
2. **外部との連携は、modelのインターフェース越しにする**：画面の取得、API、DOMの操作、保存先が該当する
3. **coreの外に公開するのは`createAnnai`のみにする**：coreを実行する側は、`createAnnai`に依存を渡して起動する

## 全体像

### 層と依存の向き

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: coreは3つの層に分け、依存はmodelに向き、拡張機能はcoreのcreateAnnaiのみを呼び出すことを示す
%% 読み手: annaiのフロントエンドを実装する開発者
flowchart LR
  APP["apps/extension（保存先と通信の実装）"]
  subgraph CORE["packages/core"]
    IDX["index.ts（createAnnai、依存の注入）"]
    UI["ui（Preact）"]
    A["adapter（page-agent、API、DOM）"]
    M["model（型、ルール、順番、インターフェース）"]
  end
  APP -->|呼び出す| IDX
  APP -.->|RawSessionStoreとRawLayoutStoreを実装する| M
  IDX -->|生成して渡す| UI
  IDX -->|生成して渡す| A
  UI -->|使う| M
  A -->|インターフェースを実装する| M
```

| 層 | 役割 | 依存してよいもの |
|---|---|---|
| model | 型、ルール、Runを進める順番（`RunController`）、パネルの位置と開閉を変更する順番（`LayoutController`）を定義する。外部との連携のインターフェース（`PageReader`、`RunApi`、`ActionExecutor`、`SessionStore`、`LayoutStore`）も定義する | `api-types`（型のみ） |
| adapter | page-agent、API、DOMの操作を実装する。外部から受け取った値を検証して、modelの型に変換する | model、`api-types`、外部のライブラリ |
| ui | Preactのコンポーネントを実装する。modelを呼び出し、状態を表示する | model、Preact |
| `index.ts` | `createAnnai`を定義する。依存を注入して起動する | すべて |

`apps/`（拡張機能、埋め込み部品）は、`createAnnai`を呼び、保存先（`RawSessionStore`、`RawLayoutStore`）と通信の関数を渡し、返された`Annai`の`toggle()`で、パネルを折りたたむか展開することのみを担当する。保存先から読み込んだ値の検証は、coreの`adapter/session`と`adapter/layout`が担当する。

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
        api-types/        api/generated/openapi.yaml から生成した型（手動で編集しない）
        model/            Action、SendablePage、RunState、Timeline、RunController、PanelLayout、LayoutController、インターフェース
        adapter/
          create-page-reader.ts  取得形式の種類から PageReader を生成する
          element-index.ts       最後に取得した画面の要素のインデックスと要素の対応（どの取得形式でも使う）
          page-reader-contract.test-helper.ts  すべての PageReader が通過する契約のテスト
          page-agent/     PageReader の実装。入力欄の値を、文字列に変換する前に除去する
            vendor/         取り込んだ page-agent の DOM の処理（MIT の著作権表示と、変更した箇所の `@edit annai` を残す）
          api/            RunApi の実装（openapi-fetch、Valibot）
          dom/            ActionExecutor の実装（クリック、入力、戻る）
          session/        保存先から読み込んだ Session の検証
          layout/         保存先から読み込んだパネルの状態の検証
        ui/               パネル、ハイライト（ui.md）
          app.tsx           描画中のエラーを捕捉し、RunView を表示する
          run-view.tsx      Run の状態に合わせて、パネルとハイライトを配置する
          use-run-state.ts  RunController の状態を受け取る hook
          messages.ts       annai が表示する固定の文言
          theme.css         annai の色（CSS の変数）
          panel/            パネル（メッセージのタイムライン、入力欄）と、パネルのみで使う hook と CSS
          highlight/        ハイライトと、ハイライトのみで使う hook と CSS
        index.ts          createAnnai
  apps/
    extension/            WXT
      entrypoints/        content script と background script
      src/
        background/       API へのリクエストの中継、content script を注入する先の判断
        content/          保存先（chrome.storage.session）、バックグラウンドスクリプトを経由する fetch
        messages.ts       content script とバックグラウンドスクリプトの間のメッセージ（Valibot）
      dev-pages/          動作確認用のページ
    widget/               埋め込み部品。後で実装する
```

## 場面ごとのルール

### 新しい処理を追加するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 1つの処理を、`RunController`の1つのメソッドにする | 必須 | 処理のエントリポイントを1か所にする |
| `RunController`は、状態を`getState()`で返し、状態の変更を`subscribe(listener)`で通知する | 必須 | uiが、modelの内部に依存せずに状態を受け取れる。Reactに移行しても、`useSyncExternalStore`にそのまま渡せる |
| ルール（例：`finish`と`unable`でRunが終了する）は、modelの関数に書く。外部から受け取った値の形式に関わるルール（例：未知の`type`は`target`のない`request`として扱う）は、adapterの検証に書く | 必須 | Preactやブラウザなしで、単体でテストできるようにする |
| uiに判断を書かない。modelが決めた状態を表示することに限定する | 必須 | 判断を1か所に集める |

### 外部を扱うとき

| ルール | 強さ | 理由 |
|---|---|---|
| インターフェースをmodelに置き、実装をadapterに置く | 必須 | modelが外部に依存せずに済む |
| page-agentを`import`するのは`adapter/page-agent`に限定する | 必須 | 自作の取得処理に替えるとき、影響を1か所にする |
| 取得形式を追加するか替えるときは、`adapter/`の下に実装を置き、`createPageReader`の種類に追加し、契約のテスト（`describePageReaderContract`）を通過させる | 必須 | 入力欄の値を出力しない、annai自身のUIを出力しない、要素のインデックスから要素を取得できる、という契約を、どの取得形式でも同じテストで保証する |
| `PageReader`の実装は、画面を取得するたびに`ElementIndex`の対応を置き換える | 必須 | 依頼の枠と、annaiの操作が、取得形式に依存せずに要素のインデックスから要素を取得できる |
| `PageReader`の実装は、annai自身のUI（Shadow Rootの中）を取得の対象から除く | 必須 | page-agentはopenモードのShadow DOMの中も取得するため、除かないとannai自身のパネルがLLMに送信され、要素のインデックスも振られる |
| `SendablePage`の`format`には、取得の実装とそのバージョンを設定する（例：`page-agent/1`）。取り込んだ処理を変更した場合はバージョンを上げる | 必須 | サーバーが、どの取得形式の結果かを記録できる |
| openapi-fetchを`import`するのは`adapter/api`に限定する。生成した型（`api-types`）は、どの層からも型として使ってよい | 必須 | 通信の方法を替えても、影響を1か所にする。同じ構造の型を重複して定義しない |
| coreから`chrome.*`や`localStorage`を呼び出さない。必要なものは`apps/`から渡す | 必須 | 埋め込み部品でも同じcoreを動作させる |
| 時刻とIDは、引数か注入で受け取る。modelの中で`Date.now()`や`crypto.randomUUID()`を呼び出さない | 必須 | テストで値を固定できるようにする |
| `Idempotency-Key`は、modelが、注入されたIDの生成関数で、1回の送信ごとに生成する。成功するまで同じキーを保持し、再送するときに使う | 必須 | 再送で操作が重複しない（[設計のapi.md](../../design/api.md)） |

### 依存を注入するとき

| ルール | 強さ | 理由 |
|---|---|---|
| 依存は`createAnnai`の中で手動で組み立てる。DIのライブラリは使わない | 必須 | 組み立てを1か所で読めるようにする |
| APIのURLなどの設定も、`createAnnai`の引数で受け取る。coreの中で`import.meta.env`を読まない | 必須 | coreを実行する側ごとに設定を変更できる |
| 通信の関数（`fetch`と同じ形）を`createAnnai`の引数で受け取り、openapi-fetchに渡す。拡張機能ではバックグラウンドスクリプトを経由して送信する関数を渡す | 必須 | content scriptからのリクエストは、ページのオリジンでCORSの制約を受ける（[設計](../../design/frontend/README.md)） |
| フロントエンドに、LLMやLangfuseのキーを置かない | 必須 | キーはサーバーのみで読む |

### パッケージとファイルを作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| 層の依存の向きは、Biomeの`noRestrictedImports`で、`import`のパスの先頭（`#/adapter/`、`#/ui/`など）を見て検証する。書き方は[style.md](style.md)の「importを書くとき」 | 必須 | 人の注意に頼らない |
| `packages/core`の`package.json`の`exports`で、`index.ts`のみを公開する | 必須 | `apps/`からcoreの中身を`import`できないようにする |
| `utils`や`common`のような、用途を限定しないフォルダを作らない | 必須 | 配置先の迷いと依存の複雑化を防ぐ |
| 1つのファイルには、関係する型と関数をまとめて置く。コンポーネントは1つのファイルに1つにする | 推奨 | TypeScriptの標準的な書き方に合わせる |
| テストは同じ名前の`.test.ts`にする（例：`action.test.ts`） | 必須 | テストと実装の対応が分かる |

### 型を作るとき

| ルール | 強さ | 理由 |
|---|---|---|
| APIと送受信する型（`Action`など）は、生成した型をそのまま使い、modelで同じ構造の型を再定義しない | 必須 | 重複して定義すると、TypeSpecを変更したときに食い違う |
| 外部から受け取った値（APIのレスポンス、保存したデータ、拡張機能の中のメッセージ）は、adapterでValibotで検証してから渡す | 必須 | 外部から受け取った値を信頼しない |
| APIのレスポンスのスキーマには、未知の`type`を受け付けるスキーマを置き、`message`があれば`target`のない`request`として扱う | 必須 | サーバーを先に更新しても、古いクライアントが停止しない（[設計のapi.md](../../design/api.md)） |
| 検証済みであることが要る型（`SendablePage`）はブランド型にし、生成する関数を1つにする | 必須 | 入力欄の値を除去し忘れた画面を、型エラーにする |
| 入力欄の値は、`PageReader`の実装が除いて返す。modelの`toSendablePage`は、実装に依存しない後処理（URLのクエリとフラグメントを除く、パスワード欄が残っていないかを検証する）をして、`SendablePage`を生成する。パスワード欄が残っている場合は、送信せずに`throw`する | 必須 | 値は文字列に変換する前にしか確実に除去できないため、取得の実装ごとに除去が必要になる。後処理は、どの実装でも同じ処理を通す |
| modelの型は`readonly`にする | 推奨 | 生成した後に変更しない |

## 例

```ts
// model/sendable-page.ts

declare const sendable: unique symbol;

// SendablePage は、入力欄の値を除いた画面を表す。toSendablePage でしか生成できない
export type SendablePage = Readonly<{ url: string; title: string; format: string; content: string }> & {
  readonly [sendable]: true;
};
```

```ts
// adapter/api/action-schema.ts

// API のレスポンスを検証する。検証した値は、生成した型の Action として使う
const KnownActionSchema = v.variant("type", [
  v.object({ type: v.literal("click"), target: v.number(), label: v.string(), message: v.string() }),
  v.object({ type: v.literal("finish"), message: v.string() }),
  // ...
]);

// 未知の type は、target のない request として扱う（設計の api.md）
const UnknownActionSchema = v.pipe(
  v.object({ type: v.string(), message: v.string() }),
  v.transform(({ message }) => ({ type: "request" as const, message })),
);

const ActionSchema = v.union([KnownActionSchema, UnknownActionSchema]);

// ✗ 検証せずに、生成した型として扱っている
const action = (await res.json()) as components["schemas"]["Action"];
```

```ts
// ✗ model の中で chrome.* を呼び出している。埋め込み部品で動作しない
await chrome.storage.session.set({ runId });
```
