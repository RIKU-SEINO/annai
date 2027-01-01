import * as v from "valibot";
import { describe, expect, it } from "vitest";
import { parseAction, RunResponseSchema } from "#/adapter/api/action-schema.ts";

const runId = "3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70";

describe("parseAction", () => {
  it.each([
    [{ type: "operate", operation: { kind: "click", target: 1 }, label: "ここ", message: "押します" }],
    [{ type: "operate", operation: { kind: "input", target: 2, value: "架空" }, label: "ここ", message: "入れます" }],
    [{ type: "operate", operation: { kind: "back" }, label: "戻る", message: "戻ります" }],
    [{ type: "operate", operation: { kind: "forward" }, label: "進む", message: "進みます" }],
    [{ type: "operate", operation: { kind: "click", target: 1 }, confirm: true, label: "ここ", message: "確定します" }],
    [{ type: "operate", operation: { kind: "click", target: 1 }, confirm: false, label: "ここ", message: "押します" }],
    [{ type: "request", message: "選んでください" }],
    [{ type: "request", targets: [4, 5], label: "住所を入力して変更する", message: "入力してください" }],
    [{ type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B", description: "補足" }] }],
    [{ type: "finish", message: "終わりました", outcome: "achieved" }],
    [{ type: "finish", message: "できません", outcome: "unachievable", reason: "not-offered" }],
  ])("対応している種類の操作 %o が返ったとき、そのまま返す", (value) => {
    // Arrange
    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual(value);
  });

  it.each([
    ["知らない type", { type: "scroll", target: 3, label: "下へ", message: "下を見てください" }],
    [
      "operate の知らない kind",
      { type: "operate", operation: { kind: "hover", target: 3 }, label: "下へ", message: "下を見てください" },
    ],
  ])("%sが返ったとき、label を残し、要素のインデックスのない request に変換する", (_name, value) => {
    // Arrange
    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual({ type: "request", label: "下へ", message: "下を見てください" });
  });

  it("知らない type が label なしで返ったとき、label のない request に変換する", () => {
    // Arrange
    const value = { type: "scroll", message: "下を見てください" };

    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual({ type: "request", message: "下を見てください" });
  });

  it.each([
    ["click に target がない", { type: "operate", operation: { kind: "click" }, label: "ここ", message: "押します" }],
    [
      "input に value がない",
      { type: "operate", operation: { kind: "input", target: 1 }, label: "ここ", message: "入れます" },
    ],
    [
      "target が負の",
      { type: "operate", operation: { kind: "click", target: -1 }, label: "ここ", message: "押します" },
    ],
    ["operate に operation がない", { type: "operate", label: "ここ", message: "押します" }],
    ["operate に label がない", { type: "operate", operation: { kind: "back" }, message: "戻ります" }],
    [
      "operate の confirm が真偽値でない",
      { type: "operate", operation: { kind: "click", target: 1 }, confirm: "yes", label: "ここ", message: "押します" },
    ],
    [
      "request の targets が21個の",
      { type: "request", targets: Array.from({ length: 21 }, (_, i) => i), message: "入力してください" },
    ],
    ["ask の選択肢が1つの", { type: "ask", message: "どちら？", options: [{ label: "A" }] }],
    ["finish に outcome がない", { type: "finish", message: "終わりました" }],
    ["finish の reason が知らない値の", { type: "finish", message: "m", outcome: "unachievable", reason: "x" }],
    ["message がない", { type: "request" }],
    ["知らない type で message がない", { type: "scroll" }],
  ])("%sとき、throw する", (_name, value) => {
    // Arrange
    // Act
    const act = () => parseAction(value);

    // Assert
    expect(act).toThrow();
  });

  it("request の targets が20個のとき、そのまま返す", () => {
    // Arrange
    const value = { type: "request", targets: Array.from({ length: 20 }, (_, i) => i), message: "入力してください" };

    // Act
    const action = parseAction(value);

    // Assert
    expect(action).toEqual(value);
  });
});

describe("RunResponseSchema", () => {
  const action = { type: "finish", message: "終わりました", outcome: "achieved" };

  it.each([
    ["previous_done がない", { run_id: runId, step: 1, action }],
    ["previous_done がある", { run_id: runId, step: 2, action, previous_done: true }],
  ])("%sとき、検証に成功する", (_name, value) => {
    // Arrange
    // Act
    const result = v.safeParse(RunResponseSchema, value);

    // Assert
    expect(result.success).toBe(true);
  });

  it.each([
    ["step がない", { run_id: runId, action }],
    ["step が0の", { run_id: runId, step: 0, action }],
    ["step が整数でない", { run_id: runId, step: 1.5, action }],
    ["previous_done が真偽値でない", { run_id: runId, step: 1, action, previous_done: "yes" }],
    ["run_id が UUID でない", { run_id: "r1", step: 1, action }],
  ])("%sとき、検証に失敗する", (_name, value) => {
    // Arrange
    // Act
    const result = v.safeParse(RunResponseSchema, value);

    // Assert
    expect(result.success).toBe(false);
  });
});
