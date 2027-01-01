import { describe, expect, it } from "vitest";
import { createValidatingLayoutStore, parseLayout } from "#/adapter/layout/validating-layout-store.ts";

describe("parseLayout", () => {
  it.each([
    ["開閉の状態だけがある", { collapsed: false }],
    ["位置と大きさがある", { collapsed: true, position: { right: 16, bottom: 24 }, size: { width: 360, height: 240 } }],
  ])("%sとき、そのまま返す", (_name, value) => {
    // Act
    const layout = parseLayout(value);

    // Assert
    expect(layout).toEqual(value);
  });

  it.each([
    ["値がない", undefined],
    ["開閉の状態がない", { position: { right: 0, bottom: 0 } }],
    ["位置が負の", { collapsed: false, position: { right: -1, bottom: 0 } }],
    ["大きさが数値でない", { collapsed: false, size: { width: "1e9", height: 100 } }],
    ["大きさが無限の", { collapsed: false, size: { width: Number.POSITIVE_INFINITY, height: 100 } }],
  ])("%sとき、undefined を返す", (_name, value) => {
    // Act
    const layout = parseLayout(value);

    // Assert
    expect(layout).toBeUndefined();
  });
});

describe("createValidatingLayoutStore", () => {
  it("形式が合わない値を読み込んだとき、undefined を返す", async () => {
    // Arrange
    const store = createValidatingLayoutStore({ load: async () => ({ collapsed: "yes" }), save: async () => {} });

    // Act
    const layout = await store.load();

    // Assert
    expect(layout).toBeUndefined();
  });
});
