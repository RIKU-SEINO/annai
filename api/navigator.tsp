import "@typespec/json-schema";

using TypeSpec.JsonSchema;

/**
 * LLM の構造化出力に使う返答のスキーマ。API の Action と同じフィールドを持つ。
 * 省略できるフィールドは値の欠落や捏造が起きやすいため、すべて必須にし、値がないときは null か空の配列にする。構造化出力は数値の範囲と配列の要素数の上限を扱えないため、制約を付けない
 */
@jsonSchema
namespace AnnaiNavigator;

@extension("additionalProperties", false)
model NavigatorAnswer {
  type: "operate" | "request" | "ask" | "finish";

  /** operate のときのみ操作を含める。ほかの種類では null にする */
  operation: NavigatorOperation | null;

  /** operate のときのみ、元に戻せない操作のため実行する前に利用者に確認するかを含める。ほかの種類では null にする */
  confirm: boolean | null;

  /** request のときのみ、枠で囲む要素のインデックスを含める。ほかの種類と、囲む要素がないときは空の配列にする */
  targets: integer[];

  label: string | null;
  message: string;

  /** ask のときのみ選択肢を含める。ほかの種類では空の配列にする */
  options: NavigatorOption[];

  /** finish のときのみ結果を含める。ほかの種類では null にする */
  outcome: "achieved" | "partially-achieved" | "unachievable" | null;

  /** outcome が partially-achieved か unachievable のときのみ原因を含める。ほかのときは null にする */
  reason: "not-offered" | "not-eligible" | "not-found" | "unclear-goal" | "unrelated-goal" | "prohibited" | "unknown" | null;

  /** 最後に表示した操作が request のときのみ、その依頼が済んだかを含める。ほかのときは null にする */
  previous_done: boolean | null;

  /** この画面から得た、目的の達成に必要な情報。なければ空の文字列にする */
  note: string;
}

@extension("additionalProperties", false)
model NavigatorOperation {
  kind: "click" | "input" | "back" | "forward";
  target: integer | null;
  value: string | null;
}

@extension("additionalProperties", false)
model NavigatorOption {
  label: string;

  /** 補足がないときは空の文字列にする */
  description: string;
}
