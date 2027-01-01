import type { RawSessionStore, Session } from "@annai/core";
import { sessionKey } from "#/storage-key.ts";

// StorageArea は、Session の保存先のうち、使うメソッドだけを表す。
// chrome.storage.session と同じシグネチャにする。
export interface StorageArea {
  // get は、key の値を含むオブジェクトを返す。
  get(key: string): Promise<Record<string, unknown>>;
  // set は、items の値を保存する。
  set(items: Record<string, unknown>): Promise<void>;
  // remove は、key の値を削除する。
  remove(key: string): Promise<void>;
}

// createTabSessionStore は、タブ tabId の Session を area に保存する RawSessionStore を生成する。
export function createTabSessionStore(area: StorageArea, tabId: number): RawSessionStore {
  const key = sessionKey(tabId);
  return {
    load: async () => (await area.get(key))[key],
    save: (session: Session) => area.set({ [key]: session }),
    clear: () => area.remove(key),
  };
}
