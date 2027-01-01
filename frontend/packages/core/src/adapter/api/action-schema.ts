import * as v from "valibot";
import type { Action, ActionType, OperationKind } from "#/model/action.ts";

// knownTypes は、このクライアントが対応している操作の種類を表す。
const knownTypes: readonly ActionType[] = ["operate", "request", "ask", "finish"];

// knownKinds は、このクライアントが対応している operate の操作の種類を表す。
const knownKinds: readonly OperationKind[] = ["click", "input", "back", "forward"];

const TargetSchema = v.pipe(v.number(), v.integer(), v.minValue(0));

const OptionSchema = v.object({ label: v.string(), description: v.optional(v.string()) });

const OperationSchema = v.variant("kind", [
  v.object({ kind: v.literal("click"), target: TargetSchema }),
  v.object({ kind: v.literal("input"), target: TargetSchema, value: v.string() }),
  v.object({ kind: v.literal("back") }),
  v.object({ kind: v.literal("forward") }),
]);

// KnownActionSchema は、対応している種類の操作を、種類ごとに定義した項目で検証する。
const KnownActionSchema = v.variant("type", [
  v.object({
    type: v.literal("operate"),
    operation: OperationSchema,
    confirm: v.optional(v.boolean()),
    label: v.string(),
    message: v.string(),
  }),
  v.object({
    type: v.literal("request"),
    targets: v.optional(v.pipe(v.array(TargetSchema), v.maxLength(20))),
    label: v.optional(v.string()),
    message: v.string(),
  }),
  v.object({
    type: v.literal("ask"),
    message: v.string(),
    options: v.pipe(v.array(OptionSchema), v.minLength(2), v.maxLength(4)),
  }),
  v.object({
    type: v.literal("finish"),
    message: v.string(),
    outcome: v.picklist(["achieved", "partially-achieved", "unachievable"]),
    reason: v.optional(
      v.picklist([
        "not-offered",
        "not-eligible",
        "not-found",
        "unclear-goal",
        "unrelated-goal",
        "prohibited",
        "unknown",
      ]),
    ),
  }),
]);

// isUnknown は、value が、対応していない種類の操作か、対応していない種類の operate であるかを返す。
function isUnknown(value: Readonly<{ type: string; operation?: unknown }>): boolean {
  if (!knownTypes.some((known) => known === value.type)) return true;
  if (value.type !== "operate") return false;
  const kind = v.safeParse(v.object({ kind: v.string() }), value.operation);
  return kind.success && !knownKinds.some((known) => known === kind.output.kind);
}

// UnknownActionSchema は、対応していない種類の操作を、要素のインデックスのない request に変換する（設計の api.md）。
const UnknownActionSchema = v.pipe(
  v.object({
    type: v.string(),
    operation: v.optional(v.unknown()),
    label: v.optional(v.string()),
    message: v.string(),
  }),
  v.check((value) => isUnknown(value)),
  v.transform(
    ({ label, message }): Action => ({ type: "request", message, ...(label === undefined ? {} : { label }) }),
  ),
);

// ActionSchema は、API のレスポンスの操作を検証し、Action に変換する。
export const ActionSchema = v.union([KnownActionSchema, UnknownActionSchema]);

// RunResponseSchema は、Run を開始または継続したときのレスポンスを検証する。
export const RunResponseSchema = v.object({
  run_id: v.pipe(v.string(), v.uuid()),
  step: v.pipe(v.number(), v.integer(), v.minValue(1)),
  action: ActionSchema,
  previous_done: v.optional(v.boolean()),
});

// ParsedAction は、ActionSchema で検証した操作を表す。
// 省略した項目に、undefined が入ることがある。
export type ParsedAction = v.InferOutput<typeof ActionSchema>;

// toAction は、検証した操作 parsed から、値が undefined の項目を除いた Action を返す。
export function toAction(parsed: ParsedAction): Action {
  return withoutUndefined(parsed) as Action;
}

// parseAction は、value を検証した Action を返す。形式が合わなければ throw する。
export function parseAction(value: unknown): Action {
  return toAction(v.parse(ActionSchema, value));
}

// withoutUndefined は、value と入れ子のオブジェクトから、値が undefined の項目を除いた値を返す。
function withoutUndefined(value: object): object {
  return Object.fromEntries(
    Object.entries(value)
      .filter(([, each]) => each !== undefined)
      .map(([key, each]) => [key, isPlainObject(each) ? withoutUndefined(each) : each]),
  );
}

// isPlainObject は、value が配列でないオブジェクトであるかを返す。
function isPlainObject(value: unknown): value is object {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
