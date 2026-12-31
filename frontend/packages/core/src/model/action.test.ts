import { describe, expect, it } from "vitest";
import { type ActionType, isDelegable, isEnding } from "#/model/action.ts";

describe("isEnding", () => {
  it.each<[ActionType, boolean]>([
    ["click", false],
    ["input", false],
    ["back", false],
    ["request", false],
    ["ask", false],
    ["finish", true],
    ["unable", true],
  ])("種類が%sのとき、%sを返す", (type, want) => {
    // Arrange
    // Act
    const got = isEnding(type);

    // Assert
    expect(got).toBe(want);
  });
});

describe("isDelegable", () => {
  it.each<[ActionType, boolean]>([
    ["click", true],
    ["input", true],
    ["back", true],
    ["request", false],
    ["ask", false],
    ["finish", false],
    ["unable", false],
  ])("種類が%sのとき、%sを返す", (type, want) => {
    // Arrange
    // Act
    const got = isDelegable(type);

    // Assert
    expect(got).toBe(want);
  });
});
