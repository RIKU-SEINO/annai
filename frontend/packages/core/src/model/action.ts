import type { components } from "#/api-types/openapi.ts";

// Action は、API が返す、次の1つの操作を表す。
export type Action = components["schemas"]["Action"];

// ActionType は、API が返す操作の種類を表す。
export type ActionType = components["schemas"]["ActionType"];

// Operation は、annai がページに対して実行する操作を表す。
export type Operation = components["schemas"]["Operation"];

// OperationKind は、annai がページに対して実行する操作の種類を表す。
export type OperationKind = components["schemas"]["OperationKind"];

// Answer は、ask への利用者の回答を表す。
export type Answer = components["schemas"]["Answer"];

// RunEvent は、前の応答の後に起きた出来事を表す。
export type RunEvent = components["schemas"]["Event"];

// targetsOf は、action が対象にする要素のインデックスを返す。
export function targetsOf(action: Action): readonly number[] {
  if (action.type === "request") return action.targets ?? [];
  const target = action.operation?.target;
  return action.type === "operate" && target !== undefined ? [target] : [];
}
