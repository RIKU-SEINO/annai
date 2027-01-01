import type { Session } from "@annai/core";
import { describe, expect, it } from "vitest";
import { createTabSessionStore, type StorageArea } from "#/content/tab-session-store.ts";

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

const session: Session = { runId: "r1", step: { kind: "ended", action: { type: "finish", message: "終わりました" } } };

describe("createTabSessionStore", () => {
  it("保存したとき、同じタブでは読み込めて、別のタブでは読み込めない", async () => {
    // arrange
    const { area } = memoryArea();
    const tab1 = createTabSessionStore(area, 1);
    const tab2 = createTabSessionStore(area, 2);

    // act
    await tab1.save(session);

    // assert
    expect(await tab1.load()).toEqual(session);
    expect(await tab2.load()).toBeUndefined();
  });

  it("削除したとき、そのタブの値だけを削除する", async () => {
    // arrange
    const { area, items } = memoryArea();
    const tab1 = createTabSessionStore(area, 1);
    const tab2 = createTabSessionStore(area, 2);
    await tab1.save(session);
    await tab2.save(session);

    // act
    await tab1.clear();

    // assert
    expect([...items.keys()]).toEqual(["annai:session:2"]);
  });
});
