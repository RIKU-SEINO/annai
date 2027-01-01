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
  type: "click" | "input" | "back" | "request" | "ask" | "finish" | "unable";
  target: integer | null;
  value: string | null;
  label: string | null;
  message: string;

  /** ask のときのみ選択肢を含める。ほかの種類では空の配列にする */
  options: NavigatorOption[];

  /** この画面から得た、目的の達成に必要な情報。なければ空の文字列にする */
  note: string;
}

@extension("additionalProperties", false)
model NavigatorOption {
  label: string;

  /** 補足がないときは空の文字列にする */
  description: string;
}
