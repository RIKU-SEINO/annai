# 設計

annaiをどう作るかを決める。目的は[計画書](../project/README.md)に書く。どれも暫定で、実装しながら変える。

## 要点

1. **画面はブラウザで取得し、判断はサーバーで実行する**：LLMのキーと判断の処理はサーバーに置き、ブラウザ側は画面の取得と表示のみを担当する
2. **1操作ずつ判断する**：画面ごとに次の1操作を返し、その結果を見て次の操作を判断する。目的を達成するまで繰り返す
3. **元に戻せる操作はannaiが自動で実行し、ほかは利用者に依頼する**：どちらにするかはLLMが1操作ずつ判断し、ブラウザ側は元に戻せない操作のおそれがあるものを決まった規則で止める

## 全体像

```mermaid
---
config:
  theme: redux-color
  layout: elk
---
%% 目的: ブラウザは画面の取得と表示のみを担当し、判断はAWSのannai APIが担当し、LLMは外部のAPIを呼び出すことを示す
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

Runは、利用者が同じタブで「最初からやり直す」を押すまで続く、1つ以上の目的のやり取りを指す。`run_id`で識別する。

1. 利用者が「請求書の送付先を変えたい」のように依頼する
2. `core`が画面の構造を取得し、目的と一緒にannai APIへ送信する
3. annai APIがLLMに問い合わせ、次の操作を1つ決めて返す
4. `core`が、操作の種類に応じて実行する
   - annaiが操作する：annaiのカーソルで、要素をクリックするか値を入力する
   - 利用者に依頼する：操作する要素を枠で囲んで説明を表示し、利用者が自分で操作する
5. 起きた出来事（操作の結果、ページの変化、利用者の回答など）と新しい画面を送信し、3から繰り返す。利用者の操作が必要なときは依頼し、利用者に確認が必要なときは質問する。どちらも、利用者が操作を終えるか回答するまで待つ（操作の種類は[api.md](api.md)の`action`）
6. `finish`（目的を達成した）か`unable`（このサイトでは達成できない）が返ると、結果を表示する。Runは終了せず、利用者が次の目的を依頼すると、それまでの履歴を引き継いで2から繰り返す

### 構成要素

| 要素 | 役割 | 技術 |
|---|---|---|
| core | 画面を取得し、操作を実行し、依頼や質問を表示する | TypeScript、page-agent |
| 拡張機能 | coreをChromeの拡張機能として動作させる | TypeScript |
| annai API | Runの進行を管理し、返す操作を検証し、LLMを呼び出す | Go、DynamoDB、AWS Lambda |
| Langfuse（外部のサービス） | LLMの評価の結果と、本番の呼び出しの記録を保存する。送る項目は[llm.md](backend/llm.md)に書く。画面の内容と目的の文（goal）は送らない | クラウドの無料枠 |

## どの文書を読むか

| 知りたいこと | 文書 |
|---|---|
| annaiが目的の依頼から結果の伝達までを繰り返す流れと、ステップごとのパネルとページの表示、エッジケースの扱い | [agent-workflow/README.md](agent-workflow/README.md) |
| ブラウザとAPIのやり取りの形、操作（action）の種類、エラー | [api.md](api.md) |
| 画面の取得方法と、パネルとページ上の表示方法 | [frontend/README.md](frontend/README.md) |
| Runの履歴の保持方法、LLMの返答の検証、サービスの分け方 | [backend/README.md](backend/README.md) |
| LLMの選択、プロンプトの内容、返答が想定と異なるときの扱い、Langfuseの使い方 | [llm.md](backend/llm.md) |
| 実行環境（AWSの構成） | [infrastructure.md](backend/infrastructure.md) |
| 画面の内容を保存する場所と期間 | [privacy.md](privacy.md) |
| コードの書き方 | ガイドライン（[バックエンド](../guidelines/backend/README.md)、[フロントエンド](../guidelines/frontend/README.md)） |

## 未決事項

| 事項 | 文書 |
|---|---|
| URLで遷移する操作、複数の欄に一度に入力する操作、ホバー、キーの入力を、`operation.kind`に追加するか | [api.md](api.md) |
| 依頼を表示している間に、利用者がannaiに質問したり事情を伝えたりする手段 | [agent-workflow](agent-workflow/README.md) |
| 画面に表示された個人情報の扱い。パスの中のIDを伏せるか | [privacy.md](privacy.md) |
| 拡張機能の権限 | [frontend/README.md](frontend/README.md) |
| LLMの返答が検証に失敗したときに、リトライするか | [backend/README.md](backend/README.md) |
| LLMに拒否されたときのレスポンス | [llm.md](backend/llm.md) |
| 認証と利用枠 | [backend/README.md](backend/README.md) |
| 独自のドメイン、WAF、ログの保存期間、AWSのアカウントの分け方 | [infrastructure.md](backend/infrastructure.md) |
