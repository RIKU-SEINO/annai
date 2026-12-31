import type { PanelLayout, RawLayoutStore } from "@annai/core";
import type { StorageArea } from "#/content/tab-session-store.ts";
import { layoutKey } from "#/storage-key.ts";

// createTabLayoutStore は、タブ tabId のパネルの状態を area に置く RawLayoutStore を生成する。
export function createTabLayoutStore(area: StorageArea, tabId: number): RawLayoutStore {
  const key = layoutKey(tabId);
  return {
    load: async () => (await area.get(key))[key],
    save: (layout: PanelLayout) => area.set({ [key]: layout }),
  };
}
