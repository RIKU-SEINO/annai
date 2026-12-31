Feature: 存在しないパス
  APIのどのエンドポイントにも当たらないリクエストは、problemで断る。
  再送の扱いを通さないので、保存先にも書かない。

  Scenario Outline: 当たらないパスやメソッドには、LLMを呼ばずにproblemを返す
    When パス"<パス>"にPOSTする
    Then ステータスが<ステータス>である
    And 問題の種類が"<種類>"である
    And LLMが0回呼ばれた

    Examples:
      | パス     | ステータス | 種類               |
      | /nope    | 404        | not-found          |
      | /healthz | 405        | method-not-allowed |
