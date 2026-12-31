import "@typespec/json-schema";

using TypeSpec.JsonSchema;

/**
 * LLM の構造化出力に使う返答の形。API の Action と同じ項目を持つ。
 * 省略できる項目は値が抜けたり作られたりしやすいので、どれも必須にし、ない値は null か空の配列にする。構造化出力は数値の範囲と配列の数の上限を扱えないので付けない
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

  /** ask のときだけ選択肢を入れる。ほかは空の配列にする */
  options: NavigatorOption[];

  /** この画面で分かった、目的に要ること。なければ空の文字列にする */
  note: string;
}

@extension("additionalProperties", false)
model NavigatorOption {
  label: string;

  /** 補足がないときは空の文字列にする */
  description: string;
}
