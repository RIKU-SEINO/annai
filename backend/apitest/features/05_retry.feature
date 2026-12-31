Feature: 送り直す
  クライアントは、リクエストごとにUUIDのキーを付ける。
  通信が切れたときは、同じキーと本文で送り直し、同じ返答を受け取る。

  Background:
    Given 次の画面がある:
      | 名前 | URL                  | 題   | 内容              |
      | トップ | https://example.com/ | トップ | [1]<a >契約情報 /> |
    And LLMは次の操作を順に返す:
      | 種類  | 番号 | 文言   | 説明           | メモ |
      | click | 1    | ここを押す | 契約情報を開きます |      |
      | click | 1    | ここを押す | 契約情報を開きます |      |

  Scenario: 同じキーと本文で送り直すと、LLMを呼ばずに同じ返答を返す
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    And 同じリクエストをもう一度送る
    Then ステータスが200である
    And 返答が前の返答と同じである
    And LLMが1回呼ばれた

  Scenario: 同じキーで本文が違うとき、422を返す
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    And 同じキーで、目的"電話番号を変えたい"で画面"トップ"から案内を始める
    Then ステータスが422である
    And 問題の種類が"idempotency-key-reused"である
    And LLMが1回呼ばれた

  Scenario Outline: キーがないか、UUIDの形でないとき、400を返す
    When キー"<キー>"を付けて、目的"住所を変えたい"で画面"トップ"から案内を始める
    Then ステータスが400である
    And 問題の種類が"<種類>"である
    And LLMが0回呼ばれた

    Examples:
      | キー | 種類                     |
      |      | idempotency-key-missing |
      | k1   | idempotency-key-invalid |
