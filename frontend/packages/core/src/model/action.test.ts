import { describe, expect, it } from "vitest";
import { type Action, targetsOf } from "#/model/action.ts";

describe("targetsOf", () => {
  it.each<[string, Action, readonly number[]]>([
    [
      "click の operate",
      { type: "operate", operation: { kind: "click", target: 3 }, label: "ここ", message: "押します" },
      [3],
    ],
    [
      "input の operate",
      { type: "operate", operation: { kind: "input", target: 0, value: "架空" }, label: "ここ", message: "入れます" },
      [0],
    ],
    ["back の operate", { type: "operate", operation: { kind: "back" }, label: "戻る", message: "戻ります" }, []],
    ["targets のある request", { type: "request", targets: [4, 7], message: "入力してください" }, [4, 7]],
    ["targets のない request", { type: "request", message: "入力してください" }, []],
    ["ask", { type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B" }] }, []],
    ["finish", { type: "finish", message: "終わりました", outcome: "achieved" }, []],
  ])("%sのとき、%j を返す", (_name, action, want) => {
    // Arrange
    // Act
    const got = targetsOf(action);

    // Assert
    expect(got).toEqual(want);
  });
});
