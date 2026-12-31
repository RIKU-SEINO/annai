import type { Action } from "#/model/action.ts";

// ExecutionResult は、annai が代わりに操作した結果を表す。
export type ExecutionResult = "done" | "failed";

// ActionExecutor は、画面の要素を操作する部品を表す。
export interface ActionExecutor {
  // execute は、action を代わりに行い、その結果を返す。
  execute(action: Action): Promise<ExecutionResult>;
  // watch は、利用者が action の要素を操作したら onActivated を呼び、見張りをやめる関数を返す。
  watch(action: Action, onActivated: () => void): () => void;
}
