import type { Operation } from "#/model/action.ts";

// ActionExecutor は、画面の要素を操作するインターフェースを表す。
export interface ActionExecutor {
  // reveal は、要素のインデックス targets の要素をすべて含む範囲が表示領域に収まるようにスクロールし、スクロールが終わると解決する。
  reveal(targets: readonly number[]): Promise<void>;
  // execute は、operation を実行し、成功したかを返す。
  execute(operation: Operation): Promise<boolean>;
}
