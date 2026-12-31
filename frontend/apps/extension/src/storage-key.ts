// sessionKeyPrefix と layoutKeyPrefix は、Session とパネルの状態を保存するキーの先頭を表す。
const sessionKeyPrefix = "annai:session:";
const layoutKeyPrefix = "annai:layout:";

// sessionKey は、タブ tabId の Session を保存するキーを返す。
// タブごとに分け、別のタブで同じ Run を続けないようにする。
export function sessionKey(tabId: number): string {
  return `${sessionKeyPrefix}${tabId}`;
}

// layoutKey は、タブ tabId のパネルの位置、大きさ、開閉を保存するキーを返す。
export function layoutKey(tabId: number): string {
  return `${layoutKeyPrefix}${tabId}`;
}

// tabKeys は、タブ tabId について保存するすべてのキーを返す。
export function tabKeys(tabId: number): string[] {
  return [sessionKey(tabId), layoutKey(tabId)];
}
