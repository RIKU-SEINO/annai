# 書き方

型で誤りを検出し、誰が書いても同じ形式のコードにする。

## 原則

1. **型で誤りを防ぐ**：`any`と型アサーションに頼らない
2. **見た目のルールはツールに任せる**：Biomeで機械的に統一する
3. **名前で役割を伝える**：文書とコードで同じ用語を使う（[common.md](../common.md)）

## 場面ごとのルール

### 型を書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| `tsconfig`で`strict`、`noUncheckedIndexedAccess`、`exactOptionalPropertyTypes`を有効にする | 必須 | 配列の範囲外や、省略した項目の誤りを型で検出する |
| `any`を使わない。Biomeの`noExplicitAny`をエラーにする | 必須 | 型検査をすり抜けさせない |
| 型が分からない値は`unknown`で受け、検証してから使う。型アサーション（`as`）で済ませない | 必須 | 外部から受け取った値を信頼しない |
| `switch`で判別可能なユニオン型を分岐するときは、最後に`never`へ代入する | 必須 | 種類が増えたときの処理漏れを、型エラーにする |
| 値がないことは、項目を省略して表す。`null`と`undefined`を混在させない | 必須 | APIの「値がないときは項目を省略する」と統一する（[api.md](../api.md)） |

### 名前を付けるとき

| ルール | 強さ | 理由 |
|---|---|---|
| 変数と関数はcamelCase、型とコンポーネントはPascalCaseにする | 必須 | TypeScriptの慣習に従う |
| ファイル名はkebab-caseにする（例：`session-store.ts`） | 必須 | 大文字小文字を区別しないファイルシステムでの誤りを避ける |
| `export default`を使わず、名前付きのexportにする | 必須 | 名前が統一され、検索しやすい |
| インターフェースの名前は、役割を表す名詞にする（例：`PageReader`、`SessionStore`）。`I`を付けない | 必須 | 何をするコンポーネントかを名前で伝える |

### importを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| パッケージの中のファイルは、`#/`から始めて拡張子まで書く（例：`#/model/action.ts`）。`#/`は`package.json`の`imports`で`src/`を指す | 必須 | どのファイルからimportしても同じ書き方になる。Node、TypeScript、Vite、Vitestが同じ設定を読み込むため、別名を2か所に書かずに済む。拡張子がないと、Viteが`imports`を解決できない |
| 相対パス（`./`、`../`）で`import`しない | 必須 | 書き方を1つにする。層のルールを、パスの先頭だけでlintで検証できる |
| 型だけを使うときは、`import type`で書く | 必須 | ビルドに不要なコードを残さない |
| ファイル同士で、循環して`import`しない | 必須 | 読み込みの順番で壊れるコードを作らない |
| 中身を再`export`するだけのファイルを作らない。パッケージの入口（`packages/core/src/index.ts`）だけは例外にする | 必須 | 定義した箇所を、`import`の行で分かるようにする |
| `import`の並びは、外部のパッケージ、`#/`の順にする | 必須 | 並び順を考えずに済む |

これらは、Biome（`noRestrictedImports`、`useImportType`、`noImportCycles`、`noBarrelFile`、`noReExportAll`、`organizeImports`）で検証する。

### コメントを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| コメントのルールは、[バックエンドのstyle.md](../backend/style.md)と同じ。公開する型と関数にはTSDocを付ける | 必須 | 書き方を統一する。TSDocはエディタに表示される |

### コードを書いたとき

| ルール | 強さ | 理由 |
|---|---|---|
| Biomeで整形とlintをする | 必須 | 見た目の議論をしない |
| CIで、Biome、`tsc --noEmit`、テストを実行する | 必須 | ルールを人の注意に頼らない |

## 例

```ts
// ✓ never で、処理漏れを型エラーにする
function describe(action: Action): string {
  switch (action.type) {
    case "click":
    case "input":
      return action.label;
    case "back":
    case "request":
    case "ask":
    case "finish":
    case "unable":
      return action.message;
    default: {
      const unhandled: never = action;
      return unhandled;
    }
  }
}

// ✗ 検証せずに型アサーションしている
const session = (await store.load()) as SessionState;
```
