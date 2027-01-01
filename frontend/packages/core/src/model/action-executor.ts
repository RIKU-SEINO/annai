import type { Action } from "#/model/action.ts";

// ExecutionResult は、annai が代行した操作の結果を表す。
export type ExecutionResult = "done" | "failed";

// ActionExecutor は、画面の要素を操作するインターフェースを表す。
export interface ActionExecutor {
  // execute は、action を代行し、その結果を返す。
  execute(action: Action): Promise<ExecutionResult>;
  // watch は、利用者が action の対象の要素を操作すると onActivated を呼ぶように監視し、監視を解除する関数を返す。
  watch(action: Action, onActivated: () => void): () => void;
}
