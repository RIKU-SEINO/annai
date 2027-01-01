# page-agentのメモ

`@page-agent/page-controller` 1.12.4（MIT）を、サンプルのページとヘッドレスのChromeで動作させて検証した結果を書く（2026-12-31）。実在のサイトと、拡張機能の中での動作は検証していない。

ソース：https://github.com/alibaba/page-agent

## 使い方

```ts
import { PageController } from '@page-agent/page-controller'

const controller = new PageController({ viewportExpansion: -1 }) // -1 はページ全体
const { url, title, header, content, footer } = await controller.getBrowserState()
await controller.cleanUpHighlights()
```

`content` は次のような文字列になる。要素のインデックスは取得するたびに振り直されるため、保存して後で使わない。

```
請求書の送付先を変更できます。
*[1]<input name=nm value=山田太郎 id=n />
*[3]<input name=ad placeholder=住所 id=a />
*[5]<button >送付先を変更 />
```

## 注意点

### 入力欄の値の一部が出力される

| 対象 | 結果 |
|---|---|
| `<input>` の初期値 | 出力される。パスワード欄の初期値も出力される |
| `<input>` と `<textarea>` に利用者が入力した文字 | 出力されない |
| `<textarea>` の初期値の文章 | 出力される |
| `contenteditable` の中の文章（メールの下書きなど） | 出力される |
| `<select>` | 選択肢がすべて出力される。どれが選択されているかは出力されない |

- `value` は既定で必ず含まれ、除く設定がない。`includeAttributes` は属性の追加しかできない
- 出力を後から正規表現で削除する方法は信頼できない。`value=山田 太郎 id=9` のように引用符がなく、値の終わりを判別できない
- `<input type=submit value=申し込む>` の `value` はボタンの名前のため、削除すると、annaiがボタンを判別できなくなる
- 対策の候補：`packages/page-controller/src/dom` を取り込み、文字列にする前の段階で、ボタン以外の `value` と、編集できる欄の文章を除く。コピーする場合はMITの著作権表示を残す

### ほかの個人情報

`header` にはページのURLとタイトルが含まれる。URLのクエリに個人情報やトークンが含まれることがあるため、そのまま送信しない。画面に表示されている氏名や住所も、通常の文章として `content` に出力される。

### インデックスの枠が画面に描画される

取得すると、クリックできる要素すべてにインデックスの枠が描画される。`cleanUpHighlights()` で削除する。

### 1つの要素のみをハイライトする機能は自作する

要素のインデックスから要素を取得する `selectorMap` は `private` で、公開された取得方法がない。

### 許可リストでは対象を絞れない

`interactiveWhitelist` は、登録した要素をクリックできるものとして扱うのみで、登録していない要素を禁止しない。操作の制限には使えない。

### 覆われた要素にもインデックスが振られる

`viewportExpansion: -1`（ページ全体）にすると、ほかの要素に覆われているかの判定（`isTopElement`）が機能しない。表示されたままのお知らせの背後にあるリンクにもインデックスが振られ、LLMがクリックできない要素を選ぶことがある（Haikuで検証した）。

### 画像の説明が出力されない

`<img>`の`alt`を出力しない。ロゴの画像のみのリンクは`*[0]<a  />`になり、表のセルが画像（「休止中」のアイコンなど）だと内容が欠落する。

### 1つのボタンに複数のインデックスが振られる

クリックできる要素の中の`span`や`div`にもインデックスが振られる。正解の判定やハイライトでは、インデックスが振られた要素とその子孫の要素を同じものとして扱う。

### iframeとShadow DOMの中の要素

同じサイトの `iframe` と、openの Shadow DOM の中のボタンは取得できる。別のサイトの `iframe` は検証していない。
