# 設計

## 概要設計

### 全体像

ブラウザ側が画面を読み取り、サーバーがLLMに尋ねて次の操作を決め、ブラウザ側がそれを画面に示す。用事が終わるまで、これを1操作ずつ繰り返す。

```mermaid
flowchart LR
    subgraph ブラウザ
        ext[拡張機能] --- core[core]
    end
    subgraph サーバー
        api[annai API] --> gw[LLM Gateway]
        api --> db[(DynamoDB)]
    end
    core --> api
    gw --> llm[外部のLLM]
```

### 依頼の流れ

1. 利用者が「請求書の送付先を変えたい」のように頼む
2. `core`が画面の構造を読み取り、依頼と一緒にannai APIへ送る
3. annai APIがLLM Gatewayを通してLLMに尋ね、次の操作を1つ決めて返す
4. `core`が、利用者の選択に応じて案内か代行をする
   - 案内：押す場所を光らせて説明を出し、利用者が自分で操作する
   - 代行：代わりに操作する
5. 操作の結果と新しい画面を送り、用事が終わるまで3から繰り返す

案内と代行で違うのは4だけで、サーバーの処理は同じ。

### 構成要素

| 要素 | 場所 | 役割 | 技術 |
|---|---|---|---|
| core | `packages/core` | 画面の読み取り、案内の表示、操作の代行 | TypeScript、page-agent |
| 拡張機能 | `packages/extension` | coreをChromeの拡張機能として動かす | TypeScript |
| annai API | `server` | 依頼の進み具合の管理、返す操作の確認 | Go、DynamoDB |
| LLM Gateway | `server` | LLMの呼び出し、キーの管理 | Go |

- coreを拡張機能から分けるのは、後で作る埋め込み部品と共有するため
- LLM GatewayをAPIから分けるのは、LLMを替えてもAPIに影響させないため。動かすときは1つのコンテナにまとめ、AWS Lambdaに置く

## 詳細設計

### API

#### 依頼を始める

```
POST /runs
```

```json
{
  "goal": "請求書の送付先を変えたい",
  "page": { "title": "会員トップ", "content": "..." }
}
```

`page.content`は、読み取った画面の構造。返答は次のとおり。

```json
{
  "run_id": "...",
  "action": {
    "type": "click",
    "target": 12,
    "label": "ここを押す",
    "message": "請求書の送付先は「契約情報」の中で変えられます"
  }
}
```

#### 続ける

```
POST /runs/{run_id}/steps
```

前の操作の結果と、新しい画面を送る。返答の形は同じ。

```json
{
  "result": "done",
  "page": { "title": "契約情報", "content": "..." }
}
```

#### actionの項目

| 項目 | 内容 |
|---|---|
| `type` | `explain`（説明だけ）、`click`、`input`、`finish`（用事が終わった） |
| `target` | 操作する要素の番号。`click`と`input`のときだけ入る |
| `value` | 入力する内容。`input`のときだけ入る |
| `label` | 押す場所の横に出す短い文言。`click`と`input`のときだけ入る |
| `message` | 窓の中に出す説明 |

`target`の番号は、画面を読み取るたびに振り直される。最後に送った画面の番号としてだけ使う。

### coreの処理

#### 画面の読み取り

1. page-agentの`getBrowserState()`で画面の構造を取り出す
2. 入力欄の値と、編集中の文章を除く
3. `cleanUpHighlights()`で、page-agentが描いた番号の枠を消す

page-agentの挙動は[page-agentのメモ](page-agent-notes.md)に書く。

#### 案内の表示

annaiの窓をページの上に重ねて出す。窓はつかんで好きな位置に動かせる。

`target`の要素を光らせてほかを少し暗くし、すぐ横に`label`を出す。詳しい説明の`message`は窓の中に出す。番号から要素を引く公開の方法がpage-agentにないため、coreで対応を持つ。

ページが変わると窓も消えるため、位置と会話を保存し、次のページで同じ場所に出し直す。保存先はcoreを呼び出す側が用意する。

### サーバーの処理

LLMの返答は、次を確かめてから返す。

- `type`が上の4つのどれかである
- `target`が、送られてきた画面の中にある

### 未決事項

- 画面のどこまでを送るか。URLを含めるか
- LLMの返答が確認を通らなかったときに、もう一度尋ねるか、分からないと伝えるか
