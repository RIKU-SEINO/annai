# 書き方

型で誤りを見つけ、誰が書いても同じ形のコードにする。

## 原則

1. **型で誤りを止める**：`any`と型アサーションに頼らない
2. **見た目のルールはツールに任せる**：Biomeで機械的に揃える
3. **名前で役割を伝える**：文書とコードで同じ言葉を使う（[common.md](../common.md)）

## 場面ごとのルール

### 型を書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| `tsconfig`で`strict`、`noUncheckedIndexedAccess`、`exactOptionalPropertyTypes`を有効にする | 必須 | 配列の範囲外や、省略した項目の誤りを型で見つける |
| `any`を使わない。Biomeの`noExplicitAny`をエラーにする | 必須 | 型の検査をすり抜けさせない |
| 型が分からない値は`unknown`で受け、検証してから使う。型アサーション（`as`）で済ませない | 必須 | 外から来た値を信じない |
| `switch`で判別可能なユニオンを分けるときは、最後に`never`へ代入する | 必須 | 種類が増えたときの扱い忘れを、型の誤りにする |
| 値がないことは、項目を省いて表す。`null`と`undefined`を混ぜない | 必須 | APIの「ないときは省く」と揃える（[api.md](../api.md)） |

### 名前を付けるとき

| ルール | 強さ | 理由 |
|---|---|---|
| 変数と関数はcamelCase、型とコンポーネントはPascalCaseにする | 必須 | TypeScriptの慣習 |
| ファイル名はkebab-caseにする（例：`session-store.ts`） | 必須 | 大文字小文字を区別しないファイルシステムでの誤りを避ける |
| `export default`を使わず、名前付きのexportにする | 必須 | 名前が揃い、探しやすい |
| インターフェースの名前は、役割を表す名詞にする（例：`PageReader`、`SessionStore`）。`I`を付けない | 必須 | 何をする部品かを名前で伝える |

### importを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| パッケージの中のファイルは、`#/`から始めて拡張子まで書く（例：`#/model/action.ts`）。`#/`は`package.json`の`imports`で`src/`を指す | 必須 | どのファイルから読んでも同じ書き方になる。Node、TypeScript、Vite、Vitestが同じ設定を読むので、別名を2か所に書かずに済む。拡張子がないと、Viteが`imports`を解決できない |
| 相対パス（`./`、`../`）で`import`しない | 必須 | 書き方を1つにする。層の決まりを、パスの先頭だけでlintで確かめられる |
| 型だけを使うときは、`import type`で書く | 必須 | ビルドに要らないコードを残さない |
| ファイル同士で、互いに`import`し合わない | 必須 | 読み込む順番で壊れるコードを作らない |
| 中身を`export`し直すだけのファイルを作らない。パッケージの入口（`packages/core/src/index.ts`）だけは例外にする | 必須 | どこで定義したかを、`import`の行で分かるようにする |
| `import`の並びは、外のパッケージ、`#/`の順にする | 必須 | 並びを考えずに済む |

これらは、Biome（`noRestrictedImports`、`useImportType`、`noImportCycles`、`noBarrelFile`、`noReExportAll`、`organizeImports`）で確かめる。

### コメントを書くとき

| ルール | 強さ | 理由 |
|---|---|---|
| コメントのルールは、[バックエンドのstyle.md](../backend/style.md)と同じ。公開する型と関数にはTSDocを付ける | 必須 | 書き方を揃える。エディタに出る |

### コードを書いたとき

| ルール | 強さ | 理由 |
|---|---|---|
| Biomeで整形とlintをする | 必須 | 見た目の議論をしない |
| CIで、Biome、`tsc --noEmit`、テストを回す | 必須 | ルールを人の注意に頼らない |

## 例

```ts
// ✓ never で、扱い忘れを型の誤りにする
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
