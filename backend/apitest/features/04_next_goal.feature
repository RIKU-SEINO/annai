Feature: 結果を伝えた後に、次の目的を受け取る
  結果を伝えても、やり取りは終了しない。利用者が次の目的を送ると、それまでの履歴を引き継いで続ける。

  Background:
    Given 次の画面がある:
      | 名前 | URL                      | タイトル | 内容              |
      | 完了 | https://example.com/done | 変更完了 | [1]<a >トップへ /> |

  Scenario: 結果を伝えた後に次の目的を送ると、前の目的のステップを履歴に含めて続ける
    Given LLMは次の操作を順に返す:
      | 種類   | 結果     | 説明                 | メモ |
      | finish | achieved | 住所の変更は終わっています |      |
      | finish | achieved | 電話番号の変更も終わっています |      |
    When 目的"住所を変えたい"で画面"完了"から始める
    And 新しい目的"電話番号も変えたい"を送って、画面"完了"に進む
    Then ステータスが200である
    And ステップの番号が2である
    And 最後にLLMへ渡した目的が"電話番号も変えたい"である
    And 最後にLLMへ渡した出来事が"goal"である
    And 最後にLLMへ渡した履歴の1ステップ目の目的が"住所を変えたい"である
    And 最後にLLMへ渡した履歴の1ステップ目の結果が"achieved"である

  Scenario: 目的を達成できないときは、結果と原因が返る
    Given LLMは次の操作を順に返す:
      | 種類   | 結果         | 原因        | 説明                             | メモ |
      | finish | unachievable | not-offered | この手続きは電話でのみ受け付けています |      |
    When 目的"住所を変えたい"で画面"完了"から始める
    Then ステータスが200である
    And 操作の種類が"finish"である
    And 結果が"unachievable"で、原因が"not-offered"である

  Scenario: 結果を伝えた後に目的以外の出来事を送ると、LLMを呼ばずに400を返す
    Given LLMは次の操作を順に返す:
      | 種類   | 結果     | 説明                 | メモ |
      | finish | achieved | 住所の変更は終わっています |      |
    When 目的"住所を変えたい"で画面"完了"から始める
    And 出来事"changed"で画面"完了"に進む
    Then ステータスが400である
    And problemのtypeが"invalid-request"である
    And LLMが1回呼ばれた
