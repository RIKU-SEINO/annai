Feature: 手順の上限
  1つの案内で進められる手順は30までとする。

  Background:
    Given 次の画面がある:
      | 名前 | URL                  | 題   | 内容              |
      | トップ | https://example.com/ | トップ | [1]<a >契約情報 /> |
    And LLMは何度でも番号1を押す操作を返す

  Scenario: 31手順目は、LLMを呼ばずに429を返す
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    And 結果"done"で画面"トップ"に29回進む
    And 結果"done"で画面"トップ"に進む
    Then ステータスが429である
    And 問題の種類が"limit-exceeded"である
    And LLMが30回呼ばれた
