Feature: 再送する
  クライアントは、リクエストごとにUUIDのキーを付ける。
  通信が切断されたときは、同じキーと本文で再送し、同じ返答を受け取る。

  Background:
    Given 次の画面がある:
      | 名前 | URL                  | タイトル | 内容              |
      | トップ | https://example.com/ | トップ | [1]<a >契約情報 /> |
    And LLMは次の操作を順に返す:
      | 種類    | 操作  | 要素のインデックス | 文言         | 説明           | メモ |
      | operate | click | 1                  | 「契約情報」を開く | 契約情報を開きます |      |
      | operate | click | 1                  | 「契約情報」を開く | 契約情報を開きます |      |

  Scenario: 同じキーと本文で再送すると、LLMを呼ばずに同じ返答を返す
    When 目的"住所を変えたい"で画面"トップ"から始める
    And 同じリクエストを再送する
    Then ステータスが200である
    And レスポンスが前のレスポンスと同じである
    And LLMが1回呼ばれた

  Scenario: 同じキーで本文が違うとき、422を返す
    When 目的"住所を変えたい"で画面"トップ"から始める
    And 同じキーで、目的"電話番号を変えたい"で画面"トップ"から始める
    Then ステータスが422である
    And problemのtypeが"idempotency-key-reused"である
    And LLMが1回呼ばれた

  Scenario Outline: キーがないか、UUIDの形でないとき、400を返す
    When キー"<キー>"を付けて、目的"住所を変えたい"で画面"トップ"から始める
    Then ステータスが400である
    And problemのtypeが"<種類>"である
    And LLMが0回呼ばれた

    Examples:
      | キー | 種類                     |
      |      | idempotency-key-missing |
      | k1   | idempotency-key-invalid |
