Feature: 案内を始める
  利用者は、目的と開いている画面を送信して案内を開始し、最初の操作を受け取る。

  Background:
    Given 次の画面がある:
      | 名前 | URL                          | タイトル | 内容                                   |
      | トップ | https://example.com/         | トップ | [1]<a >契約情報 />\n[2]<a >お知らせ /> |

  Scenario: 目的と画面を送ると、run_id と最初の操作が返る
    Given LLMは次の操作を順に返す:
      | 種類  | 要素のインデックス | 文言   | 説明                 | メモ |
      | click | 1    | ここを押す | 契約情報から変えられます |      |
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    Then ステータスが200である
    And run_idがUUIDである
    And 操作の種類が"click"である
    And 操作の要素のインデックスが1である
    And LLMが1回呼ばれた

  Scenario: 目的が空のとき、LLMを呼ばずに400を返す
    When 目的""で画面"トップ"から案内を始める
    Then ステータスが400である
    And problemのtypeが"invalid-request"である
    And LLMが0回呼ばれた

  Scenario: 画面の内容が上限を超えるとき、LLMを呼ばずに413を返す
    When 目的"住所を変えたい"で、内容が100001文字の画面から案内を始める
    Then ステータスが413である
    And problemのtypeが"page-too-large"である
    And LLMが0回呼ばれた

  Scenario: LLMが画面にない要素のインデックスを返したとき、502を返す
    Given LLMは次の操作を順に返す:
      | 種類  | 要素のインデックス | 文言 | 説明 | メモ |
      | click | 9    | ここ | 押す |      |
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    Then ステータスが502である
    And problemのtypeが"invalid-answer"である
