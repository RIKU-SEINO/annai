import type { Action } from "#/model/action.ts";
import type { AnnaiError } from "#/model/annai-error.ts";
import type { Timeline } from "#/model/timeline.ts";

// Problem は、Run が停止した理由を表す。unexpected は、想定していないエラーを表す。
export type Problem = AnnaiError["kind"] | "unexpected";

// Cursor は、annai のカーソルを移動させる要素を表す。
// seq は、同じ要素のインデックスへの移動を区別するため、移動させるたびに増やす。
export type Cursor = Readonly<{ target: number; seq: number }>;

// RunPart は、どの段階にも共通する、タイムラインと annai のカーソルを表す。
type RunPart = Readonly<{ timeline: Timeline; cursor?: Cursor }>;

// RunState は、ui に渡す Run の状態を表す。
export type RunState =
  | Readonly<{ phase: "idle" }>
  | (RunPart & Readonly<{ phase: "sending" }>)
  // operating は、annai が operate を実行する前の段階を表す。
  | (RunPart & Readonly<{ phase: "operating"; action: Action }>)
  // confirm は、元に戻せないおそれがあるため、実行する前に利用者に確認している operate であることを表す。
  | (RunPart & Readonly<{ phase: "showing"; action: Action; confirm: boolean }>)
  | (RunPart & Readonly<{ phase: "finished" }>)
  | (RunPart & Readonly<{ phase: "stopped" }>)
  | (RunPart & Readonly<{ phase: "failed"; problem: Problem; canRetry: boolean }>);

// InputKind は、入力欄で受け付ける入力の種類を表す。none は、何も受け付けないことを表す。
export type InputKind = "goal" | "answer" | "none";

// acceptedInput は、state のときに入力欄で受け付ける入力の種類を返す。
export function acceptedInput(state: RunState): InputKind {
  if (state.phase === "idle" || state.phase === "finished" || state.phase === "stopped") return "goal";
  if (state.phase === "showing" && state.action.type === "ask") return "answer";
  return "none";
}
