import type { Action } from "#/model/action.ts";
import type { AnnaiError } from "#/model/annai-error.ts";
import type { Timeline } from "#/model/timeline.ts";

// Problem は、Run が停止した理由を表す。unexpected は、想定していないエラーを表す。
export type Problem = AnnaiError["kind"] | "unexpected";

// GoalPart は、Run を開始した目的と、それまでのタイムラインを表す。
// goal を含まない Session から継続したときは、目的がない。
type GoalPart = Readonly<{ goal?: string; timeline: Timeline }>;

// RunState は、ui に渡す Run の状態を表す。
export type RunState =
  | Readonly<{ phase: "idle" }>
  | (GoalPart & Readonly<{ phase: "sending" }>)
  | (GoalPart & Readonly<{ phase: "showing"; action: Action }>)
  | (GoalPart & Readonly<{ phase: "ended"; action: Action }>)
  | (GoalPart & Readonly<{ phase: "failed"; problem: Problem; canRetry: boolean }>);

// InputKind は、入力欄で受け付ける入力の種類を表す。none は、何も受け付けないことを表す。
export type InputKind = "goal" | "answer" | "none";

// acceptedInput は、state のときに入力欄で受け付ける入力の種類を返す。
export function acceptedInput(state: RunState): InputKind {
  if (state.phase === "idle") return "goal";
  if (state.phase === "showing" && state.action.type === "ask") return "answer";
  return "none";
}
