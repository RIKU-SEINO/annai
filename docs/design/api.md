# API

ブラウザ側（core）とannai APIのやり取りの形を決める。書き方（TypeSpec、エラーの形）は[ガイドラインのapi.md](../guidelines/api.md)に書く。

## 要点

1. **エンドポイントは2つだけ**：Runを開始する、続ける
2. **返すのは、次の操作（action）1つ**：案内でも代行でも同じ形
3. **要素の番号は、最後に送った画面でだけ使える**：画面を読み取るたびに再採番される

## 全体像

```mermaid
---
config:
  theme: redux-color
  layout: elk
  themeCSS: '.actor { fill: #FFFFFF !important; stroke: #28253D !important; stroke-width: 2px !important; } .messageLine1 { stroke: #999999 !important; }'
---
%% 目的: Runを始めて、目的を果たすまで「結果と新しい画面を送る → 次の操作が返る」を繰り返すことを示す
%% 読み手: annaiの開発者
sequenceDiagram
  box rgb(240,253,250) ブラウザ
    participant C as core
  end
  box rgb(255,247,237) AWS
    participant A as annai API
  end
  C->>A: POST /runs（目的と画面）
  A->>C: run_id と次の操作
  loop 目的を果たすまで
    Note over C: 案内か代行をする
    C->>A: POST /runs/{run_id}/steps（結果と新しい画面）
    A->>C: 次の操作
  end
```

## Runを開始する

```
POST /runs
```

```json
{
  "goal": "請求書の送付先を変えたい",
  "page": { "url": "https://example.com/mypage", "title": "会員トップ", "format": "page-agent/1", "content": "..." }
}
```

`page.content`は、読み取った画面の構造。`page.format`は、読み取り方とそのバージョン（例：`page-agent/1`）。サーバーは、プロンプトが対応している`format`だけを受け付ける。新しい`format`は、サーバーが先に対応してから、クライアントを出す。読み取り方が変わると、同じ画面でも`content`の形が変わるので、サーバーは`Decision`に記録し、評価をバージョンごとに分ける。`page.url`は、オリジンとパスだけ（クエリとフラグメントを除く。[privacy.md](privacy.md)）。返答は次のとおり。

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

## 続ける

```
POST /runs/{run_id}/steps
```

前の操作の結果と、新しい画面を送る。返答の形は「始める」と同じ。

```json
{
  "result": "done",
  "page": { "url": "https://example.com/contract", "title": "契約情報", "format": "page-agent/1", "content": "..." }
}
```

## 再送

通信が切れてクライアントが同じリクエストを送り直しても、LLMに二度問い合わせず、履歴に同じ操作を二度足さないようにする。

| 点 | 決めたこと |
|---|---|
| 方法 | 2つのエンドポイントとも、`Idempotency-Key`ヘッダーを必須にする。値はクライアントがリクエストごとに作るUUID。送り直すときは同じ値を使う |
| 保存するもの | キー、リクエストの本文のハッシュ、成功した返答。保存してから1時間で消す |
| 同じキーで、処理が終わっている | 保存した返答をそのまま返す |
| 同じキーで、処理中 | 409を返す。「処理中」の印には、Lambdaの上限時間以上の短い期限を付ける。Lambdaはその時間で必ず止まるので、期限の後に同じリクエストを処理し直しても、二重にはならない。処理の途中でサーバーが止まっても、期限が過ぎれば処理していないものとして扱い、送り直しを受け付ける |
| 同じキーで、本文が違う | 422を返す |
| 失敗した返答 | 保存しない。送り直せば、もう一度処理する |

## action

| 項目 | 内容 |
|---|---|
| `type` | `explain`、`click`、`input`、`back`、`finish`のどれか（下の表） |
| `target` | 操作する要素の番号。`click`と`input`のときだけ入る |
| `value` | 入力する内容。`input`のときだけ入る |
| `label` | 押す場所の横に出す短い文言。`click`と`input`のときだけ入る |
| `message` | パネルの中に出す説明 |

`type`の使い分け：

| `type` | 使うとき |
|---|---|
| `click` | 要素を押す |
| `input` | 入力欄に入力するか、選択肢から選ぶ |
| `back` | 前の画面に戻る。進んだ先が行き止まりだったときに使う。代行ではブラウザで戻り、案内では戻るように伝える |
| `explain` | 説明だけをする。情報を知りたいという目的に、画面の内容から答えるとき、その画面では進められないとき、確信が持てないとき |
| `finish` | 利用者が目的とした操作（申し込み、変更など）が、すでに終わっているとき。情報を答えるだけのときは使わない |

クライアントは、知らない`type`が返ったら`message`だけを出す。サーバーを先に更新しても、古い拡張機能が止まらないようにするため。

## エラー

形はRFC 9457に従う（[ガイドラインのapi.md](../guidelines/api.md)）。

| 状況 | 返答 |
|---|---|
| 入力がルールに合わない。`Idempotency-Key`がない。サーバーが対応していない`format` | 400 |
| Run（`run_id`）が見つからない | 404。期限で消えたRunも含む |
| 同じRunが同時に更新された。同じ`Idempotency-Key`のリクエストが処理中 | 409 |
| 同じ`Idempotency-Key`で、本文が違う | 422 |
| 利用上限を超えた | 429。利用枠を入れたら使う（[backend/README.md](backend/README.md)の未決事項） |
| LLMの返答がルールに合わない（画面にない番号など） | 502。利用者の誤りではないので400にしない |
| LLMが混んでいる | 503と`Retry-After` |
| LLMが使えない（認証、残高など） | 503。利用者には「今は使えない」と伝える |
| そのほか | 500。詳細は返さない |

## 未決事項

- **利用者に質問する操作を足すか**：説明を返すと案内が終わるので、行き止まりのページで「予約番号を入れてください」と説明して終える失敗があった
- **`result`に入る値**：決めてあるのは`done`だけ。操作に失敗したとき（`failed`）、利用者がその操作を飛ばしたとき（`skipped`）などを足すか
