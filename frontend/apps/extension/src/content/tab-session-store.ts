import type { RawSessionStore, Session } from "@annai/core";
import { sessionKey } from "#/storage-key.ts";

// StorageArea は、Session を置く保存先のうち、使う操作だけを表す。chrome.storage.session と同じ形にする。
export interface StorageArea {
  // get は、key の値を持つオブジェクトを返す。
  get(key: string): Promise<Record<string, unknown>>;
  // set は、items の値を保存する。
  set(items: Record<string, unknown>): Promise<void>;
  // remove は、key の値を消す。
  remove(key: string): Promise<void>;
}

// createTabSessionStore は、タブ tabId の Session を area に置く RawSessionStore を生成する。
export function createTabSessionStore(area: StorageArea, tabId: number): RawSessionStore {
  const key = sessionKey(tabId);
  return {
    load: async () => (await area.get(key))[key],
    save: (session: Session) => area.set({ [key]: session }),
    clear: () => area.remove(key),
  };
}
