import type { components } from "#/api-types/openapi.ts";

// Action は、API が返す次の1操作を表す。
export type Action = components["schemas"]["Action"];

// ActionType は、API が返す操作の種類を表す。
export type ActionType = components["schemas"]["ActionType"];

// StepResult は、前の操作の結果を表す。
export type StepResult = components["schemas"]["StepResult"];

// Answer は、ask への利用者の答えを表す。
export type Answer = components["schemas"]["Answer"];

// endingTypes は、Run を終える操作の種類を表す。
const endingTypes: ReadonlySet<ActionType> = new Set<ActionType>(["finish", "unable"]);

// delegableTypes は、annai が代わりに操作できる操作の種類を表す。
const delegableTypes: ReadonlySet<ActionType> = new Set<ActionType>(["click", "input", "back"]);

// isEnding は、操作の種類 type が Run を終えるかを返す。
export function isEnding(type: ActionType): boolean {
  return endingTypes.has(type);
}

// isDelegable は、操作の種類 type を annai が代わりに操作できるかを返す。
export function isDelegable(type: ActionType): boolean {
  return delegableTypes.has(type);
}
