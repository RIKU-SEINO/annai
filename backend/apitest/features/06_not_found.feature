Feature: 見つからない案内
  期限が切れたか、存在しない案内を続けようとすると、404を返す。

  Background:
    Given 次の画面がある:
      | 名前 | URL                  | 題   | 内容              |
      | トップ | https://example.com/ | トップ | [1]<a >契約情報 /> |

  Scenario Outline: 存在しない案内を続けると、LLMを呼ばずに404を返す
    When run_id"<run_id>"の案内を、画面"トップ"で続ける
    Then ステータスが404である
    And 問題の種類が"run-not-found"である
    And LLMが0回呼ばれた

    Examples:
      | run_id                               |
      | 3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70 |
      | run-1                                |
