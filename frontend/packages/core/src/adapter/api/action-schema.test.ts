import { describe, expect, it } from "vitest";
import { parseAction } from "#/adapter/api/action-schema.ts";

describe("parseAction", () => {
  it("知らないtypeが返ったとき、targetのないrequestとして扱う", () => {
    // Arrange
    const value = { type: "scroll", target: 3, message: "下を見てください" };

    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual({ type: "request", message: "下を見てください" });
  });

  it.each([
    [{ type: "click", target: 1, label: "ここ", message: "押してください" }],
    [{ type: "input", target: 2, value: "架空", label: "ここ", message: "入れてください" }],
    [{ type: "back", message: "戻ってください" }],
    [{ type: "request", message: "選んでください" }],
    [{ type: "request", target: 4, message: "選んでください" }],
    [{ type: "request", target: 4, label: "住所を入力して変更する", message: "選んでください" }],
    [{ type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B", description: "補足" }] }],
    [{ type: "finish", message: "終わりました" }],
    [{ type: "unable", message: "できません" }],
  ])("対応している種類の操作 %o が返ったとき、そのまま返す", (value) => {
    // Arrange
    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual(value);
  });

  it.each([
    ["click に target がない", { type: "click", label: "ここ", message: "押してください" }],
    ["target が負", { type: "click", target: -1, label: "ここ", message: "押してください" }],
    ["ask の選択肢が1つの", { type: "ask", message: "どちら？", options: [{ label: "A" }] }],
    ["message がない", { type: "finish" }],
    ["対応していない type で message がない", { type: "scroll" }],
  ])("%sとき、throw する", (_name, value) => {
    // Arrange
    // Act
    const act = () => parseAction(value);

    // Assert
    expect(act).toThrow();
  });
});
