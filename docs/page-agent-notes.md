# page-agentのメモ

`@page-agent/page-controller` 1.12.4（MIT）を、見本のページとヘッドレスのChromeで動かして確かめた（2026-12-31）。実在のサイトと、拡張機能の中では、まだ試していない。

ソース：https://github.com/alibaba/page-agent

## 使い方

```ts
import { PageController } from '@page-agent/page-controller'

const controller = new PageController({ viewportExpansion: -1 }) // -1 はページ全体
const { url, title, header, content, footer } = await controller.getBrowserState()
await controller.cleanUpHighlights()
```

`content` は次のような文字列になる。番号は取り出すたびに振り直されるので、保存して後で使わない。

```
請求書の送付先を変更できます。
*[1]<input name=nm value=山田太郎 id=n />
*[3]<input name=ad placeholder=住所 id=a />
*[5]<button >送付先を変更 />
```

## 気をつけること

### 入力欄の中身が一部出る

| 対象 | 結果 |
|---|---|
| `<input>` に最初から入っている値 | 出る。パスワード欄の初期値も出る |
| `<input>` と `<textarea>` に利用者が打った文字 | 出ない |
| `<textarea>` に最初から入っている文章 | 出る |
| `contenteditable` の中の文章（メールの下書きなど） | 出る |
| `<select>` | 選択肢がすべて出る。どれが選ばれているかは出ない |

- `value` は既定で必ず含まれ、外す設定がない。`includeAttributes` は追加しかできない
- 出力を後から正規表現で消すのは危ない。`value=山田 太郎 id=9` のように引用符がなく、値の終わりを見分けられない
- `<input type=submit value=申し込む>` の `value` はボタンの名前なので、消すと案内できなくなる
- 対策の候補：`packages/page-controller/src/dom` を取り込み、文字列にする前の段階で、ボタン以外の `value` と、編集できる欄の文章を除く。コピーするならMITの著作権表示を残す

### ほかの個人情報

`header` にはページのURLとタイトルが入る。URLのクエリに個人情報やトークンが入ることがあるので、そのまま送らない。画面に表示されている氏名や住所も、ふつうの文章として `content` に出る。

### 番号の枠が画面に出る

取り出すと、押せる要素すべてに番号の枠が描かれる。`cleanUpHighlights()` で消す。

### 1か所だけ強調する機能は自分で作る

番号から要素を引く `selectorMap` は `private` で、公開された取得方法がない。

### 許可リストでは対象を絞れない

`interactiveWhitelist` は、載せた要素を押せるものとして扱うだけで、載せていない要素を禁止しない。操作の制限には使えない。

### 隠れた要素にも番号が付く

`viewportExpansion: -1`（ページ全体）にすると、手前に何かが重なっているかの確認（`isTopElement`）が働かない。開いたままのお知らせの裏にあるリンクにも番号が付き、LLMが押せない要素を選ぶことがある（Haikuで確かめた）。

### 画像の説明が出ない

`<img>`の`alt`を出さない。ロゴの画像だけのリンクは`*[0]<a  />`になり、表のセルが画像（「休止中」のアイコンなど）だと中身が消える。

### 1つのボタンに番号が複数付く

押せる要素の中の`span`や`div`にも番号が付く。正解の判定や強調では、番号の要素とその中の要素を同じものとして扱う。

### 枠の中の要素

同じサイトの `iframe` と、開いた Shadow DOM の中のボタンは取り出せた。別のサイトの `iframe` は試していない。
