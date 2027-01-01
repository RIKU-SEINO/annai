import type { PanelLayout } from "@annai/core";
import { describe, expect, it } from "vitest";
import { createTabLayoutStore } from "#/content/tab-layout-store.ts";
import type { StorageArea } from "#/content/tab-session-store.ts";

// memoryArea は、値をメモリに保持する StorageArea と、その中身を返す。
function memoryArea(): { area: StorageArea; items: Map<string, unknown> } {
  const items = new Map<string, unknown>();
  return {
    area: {
      get: async (key) => (items.has(key) ? { [key]: items.get(key) } : {}),
      set: async (values) => {
        for (const [key, value] of Object.entries(values)) items.set(key, value);
      },
      remove: async (key) => {
        items.delete(key);
      },
    },
    items,
  };
}

const layout: PanelLayout = { collapsed: true, position: { right: 16, bottom: 16 } };

describe("createTabLayoutStore", () => {
  it("保存したとき、同じタブでは読み込めて、別のタブでは読み込めない", async () => {
    // arrange
    const { area, items } = memoryArea();
    const tab1 = createTabLayoutStore(area, 1);
    const tab2 = createTabLayoutStore(area, 2);

    // act
    await tab1.save(layout);

    // assert
    expect(await tab1.load()).toEqual(layout);
    expect(await tab2.load()).toBeUndefined();
    expect([...items.keys()]).toEqual(["annai:layout:1"]);
  });
});
