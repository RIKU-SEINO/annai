import type { Action } from "#/model/action.ts";
import type { AnnaiError } from "#/model/annai-error.ts";
import type { Timeline } from "#/model/timeline.ts";

// Problem は、Run が止まった理由を表す。unexpected は、想定していない誤りを表す。
export type Problem = AnnaiError["kind"] | "unexpected";

// GoalPart は、Run を始めた目的と、ここまでのタイムラインを表す。
// 目的を保存する前の Run から続けたときは、目的を持たない。
type GoalPart = Readonly<{ goal?: string; timeline: Timeline }>;

// RunState は、ui に見せる Run の状態を表す。
export type RunState =
  | Readonly<{ phase: "idle" }>
  | (GoalPart & Readonly<{ phase: "sending" }>)
  | (GoalPart & Readonly<{ phase: "showing"; action: Action }>)
  | (GoalPart & Readonly<{ phase: "ended"; action: Action }>)
  | (GoalPart & Readonly<{ phase: "failed"; problem: Problem; canRetry: boolean }>);

// InputKind は、入力欄で受け付けるものを表す。none は、いまは何も受け付けないことを表す。
export type InputKind = "goal" | "answer" | "none";

// acceptedInput は、state のときに入力欄で受け付けるものを返す。
export function acceptedInput(state: RunState): InputKind {
  if (state.phase === "idle") return "goal";
  if (state.phase === "showing" && state.action.type === "ask") return "answer";
  return "none";
}
