Feature: 存在しないパス
  APIのどのエンドポイントにも該当しないリクエストは、problemで拒否する。
  Idempotency-Key のミドルウェアを通さないため、保存先にも書き込まない。

  Scenario Outline: 該当しないパスやメソッドには、LLMを呼ばずにproblemを返す
    When パス"<パス>"にPOSTする
    Then ステータスが<ステータス>である
    And problemのtypeが"<種類>"である
    And LLMが0回呼ばれた

    Examples:
      | パス     | ステータス | 種類               |
      | /nope    | 404        | not-found          |
      | /healthz | 405        | method-not-allowed |
