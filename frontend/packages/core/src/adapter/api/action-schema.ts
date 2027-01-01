import * as v from "valibot";
import type { Action, ActionType } from "#/model/action.ts";

// knownTypes は、このクライアントが対応している操作の種類を表す。
const knownTypes: readonly ActionType[] = ["click", "input", "back", "request", "ask", "finish", "unable"];

const TargetSchema = v.pipe(v.number(), v.integer(), v.minValue(0));

const OptionSchema = v.object({ label: v.string(), description: v.optional(v.string()) });

// KnownActionSchema は、対応している種類の操作を、種類ごとに定義した項目で検証する。
const KnownActionSchema = v.variant("type", [
  v.object({ type: v.literal("click"), target: TargetSchema, label: v.string(), message: v.string() }),
  v.object({
    type: v.literal("input"),
    target: TargetSchema,
    value: v.string(),
    label: v.string(),
    message: v.string(),
  }),
  v.object({ type: v.literal("back"), message: v.string() }),
  v.object({
    type: v.literal("request"),
    target: v.optional(TargetSchema),
    label: v.optional(v.string()),
    message: v.string(),
  }),
  v.object({
    type: v.literal("ask"),
    message: v.string(),
    options: v.pipe(v.array(OptionSchema), v.minLength(2), v.maxLength(4)),
  }),
  v.object({ type: v.literal("finish"), message: v.string() }),
  v.object({ type: v.literal("unable"), message: v.string() }),
]);

// UnknownActionSchema は、対応していない種類の操作を、要素のインデックスのない request に変換する（設計の api.md）。
const UnknownActionSchema = v.pipe(
  v.object({
    type: v.pipe(
      v.string(),
      v.check((type) => !knownTypes.some((known) => known === type)),
    ),
    message: v.string(),
  }),
  v.transform(({ message }): Action => ({ type: "request", message })),
);

// ActionSchema は、API のレスポンスの操作を検証し、Action に変換する。
export const ActionSchema = v.union([KnownActionSchema, UnknownActionSchema]);

// RunResponseSchema は、Run を開始または継続したときのレスポンスを検証する。
export const RunResponseSchema = v.object({ run_id: v.pipe(v.string(), v.uuid()), action: ActionSchema });

// ParsedAction は、ActionSchema で検証した操作を表す。
// 省略した項目に、undefined が入ることがある。
export type ParsedAction = v.InferOutput<typeof ActionSchema>;

// toAction は、検証した操作 parsed から、値が undefined の項目を除いた Action を返す。
export function toAction(parsed: ParsedAction): Action {
  return Object.fromEntries(Object.entries(parsed).filter(([, value]) => value !== undefined)) as Action;
}

// parseAction は、value を検証した Action を返す。形式が合わなければ throw する。
export function parseAction(value: unknown): Action {
  return toAction(v.parse(ActionSchema, value));
}
