# 設計

annaiをどう作るかを決める。目的は[計画書](../project/README.md)に書く。どれも仮置きで、作りながら変える。

## 要点

1. **画面はブラウザで読み、判断はサーバーでする**：LLMのキーと判断はサーバーに置き、ブラウザ側は読み取りと表示だけをする
2. **1操作ずつ決める**：画面ごとに次の1操作を返し、その結果を見て次を決める。目的を達成するまで繰り返す
3. **案内と代行で、サーバーの処理は同じ**：違うのは、ブラウザ側で操作を見せるか、代わりに行うかだけ

## 全体像

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: ブラウザは読み取りと表示だけ、判断はAWSのannai APIがして、LLMは外部のAPIを呼ぶことを示す
%% 読み手: annaiの開発者
flowchart LR
  subgraph BR["ブラウザ"]
    EXT["拡張機能か埋め込み部品"]
    CORE["core"]
  end
  subgraph AWS["AWS（東京リージョン）"]
    subgraph API["annai API"]
      FLOW["処理の流れ"]
      LLM["LLMの呼び出し"]
    end
    DB[("DynamoDB（履歴）")]
  end
  subgraph EXTN["外部のサービス"]
    CL["LLM"]
    LF["Langfuse"]
  end
  LLM -->|バージョンなどを記録| LF
  EXT --- CORE
  CORE <-->|画面 → 次の操作| FLOW
  FLOW -->|履歴を読み書き| DB
  FLOW -->LLM
  LLM -->|問い合わせる| CL
  style BR fill:#F0FDFA,stroke:#2DD4BF
  style AWS fill:#FFF7ED,stroke:#FB923C
  style API fill:#FEFCE8,stroke:#FACC15
  style EXTN fill:#F5F3FF,stroke:#A78BFA
  linkStyle 0 stroke:#999
```

### Runの流れ

Runは、利用者が1つの目的を達成するまでの一連のやり取り。`run_id`で見分ける。

1. 利用者が「請求書の送付先を変えたい」のように頼む
2. `core`が画面の構造を読み取り、目的と一緒にannai APIへ送る
3. annai APIがLLMに問い合わせ、次の操作を1つ決めて返す
4. `core`が、利用者の選択に応じて案内か代行をする
   - 案内：押す場所をハイライトして説明を出し、利用者が自分で操作する
   - 代行：代わりに操作する
5. 操作の結果と新しい画面を送り、3から繰り返す。利用者の操作が要るときは頼み、利用者に確かめたいときは聞く。どちらも、利用者が終えるか答えるまで待つ（操作の種類は[api.md](api.md)の`action`）
6. `finish`（目的を達成した）か`unable`（このサイトでは達成できない）が返ったら、Runは終わる

### 構成要素

| 要素 | 役割 | 技術 |
|---|---|---|
| core | 画面の読み取り、案内の表示、操作の代行 | TypeScript、page-agent |
| 拡張機能 | coreをChromeの拡張機能として動かす | TypeScript |
| annai API | Runの進み具合の管理、返す操作の確認、LLMの呼び出し | Go、DynamoDB、AWS Lambda |
| Langfuse（外部のサービス） | LLMの評価の結果と、本番の呼び出しの記録を残す。送る項目は[llm.md](backend/llm.md)に書く。画面の内容と目的の文（goal）は送らない | クラウドの無料枠 |

## どの文書を読むか

| 知りたいこと | 文書 |
|---|---|
| annaiが受け止める場面（操作の型を変えるときに漏れを確かめる） | [user-stories.md](user-stories.md) |
| ブラウザとAPIのやり取りの形、操作（action）の種類、エラー | [api.md](api.md) |
| 画面の読み取り方、案内の出し方 | [frontend/README.md](frontend/README.md) |
| Runの履歴の持ち方、LLMの返答の検証、サービスの分け方 | [backend/README.md](backend/README.md) |
| モデル、プロンプトの内容、返答が思いどおりでないとき、Langfuseの使い方 | [llm.md](backend/llm.md) |
| どこで動かすか（AWSの構成） | [infrastructure.md](backend/infrastructure.md) |
| 画面の内容をどこにどれだけ残すか | [privacy.md](privacy.md) |
| コードの書き方 | ガイドライン（[バックエンド](../guidelines/backend/README.md)、[フロントエンド](../guidelines/frontend/README.md)） |

## 未決事項

| 事項 | 文書 |
|---|---|
| 利用者から話しかける手段、複数の欄に入れる操作、URLで移る操作、別のサイトや新しいタブに移るときの扱い | [user-stories.md](user-stories.md) |
| 画面に表示された個人情報の扱い。パスの中のIDを伏せるか | [privacy.md](privacy.md) |
| 拡張機能の権限 | [frontend/README.md](frontend/README.md) |
| LLMの返答が確認を通らなかったときに、リトライするか | [backend/README.md](backend/README.md) |
| LLMに断られたときの返し方 | [llm.md](backend/llm.md) |
| 認証と利用枠 | [backend/README.md](backend/README.md) |
| 独自のドメイン、WAF、ログの保存期間、AWSのアカウントの分け方 | [infrastructure.md](backend/infrastructure.md) |
