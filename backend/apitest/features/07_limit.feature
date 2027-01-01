Feature: ステップの上限
  1つの案内で追加できるステップは30までとする。

  Background:
    Given 次の画面がある:
      | 名前 | URL                  | タイトル | 内容              |
      | トップ | https://example.com/ | トップ | [1]<a >契約情報 /> |
    And LLMは何度でも要素のインデックス1をクリックする操作を返す

  Scenario: 31ステップ目は、LLMを呼ばずに429を返す
    When 目的"住所を変えたい"で画面"トップ"から案内を始める
    And 結果"done"で画面"トップ"に29回進む
    And 結果"done"で画面"トップ"に進む
    Then ステータスが429である
    And problemのtypeが"limit-exceeded"である
    And LLMが30回呼ばれた
