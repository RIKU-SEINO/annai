import type { Action, Answer } from "#/model/action.ts";

// CardStatus は、タイムラインの操作の状態を表す。
// current は表示中の操作を、waiting は済んだかを annai がまだ判断していない依頼を表す。
export type CardStatus = "current" | "waiting" | "done" | "skipped" | "failed";

// TimelineEntry は、パネルに順に並べる1件のエントリを表す。
// confirm は、元に戻せないおそれがあるため、実行する前に利用者に確認した operate を表す。
export type TimelineEntry =
  | Readonly<{ kind: "goal"; text: string }>
  | Readonly<{ kind: "answer"; text: string }>
  | Readonly<{ kind: "action"; action: Action; status: CardStatus; confirm?: true }>
  | Readonly<{ kind: "stopped" }>;

// Timeline は、Run の中の目的、annai が表示した操作、利用者の回答を、古い順に並べたリストを表す。
export type Timeline = readonly TimelineEntry[];

// maxTimelineEntries は、保持するエントリの件数の上限を表す。
export const maxTimelineEntries = 60;

// appendEntry は、timeline の最後に entry を追加したリストを返す。
export function appendEntry(timeline: Timeline, entry: TimelineEntry): Timeline {
  return capped([...timeline, entry]);
}

// appendAction は、timeline の最後に action を追加したリストを返す。
// finish は待つ操作がないため、追加した時点で済んだ状態にする。
export function appendAction(timeline: Timeline, action: Action, confirm: boolean): Timeline {
  const status: CardStatus = action.type === "finish" ? "done" : "current";
  return appendEntry(timeline, { kind: "action", action, status, ...(confirm ? { confirm: true } : {}) });
}

// settleCurrent は、表示中の操作を status の状態にしたリストを返す。
export function settleCurrent(timeline: Timeline, status: Exclude<CardStatus, "current">): Timeline {
  return updateLast(timeline, "current", status);
}

// markPreviousDone は、済んだかをまだ判断していない最後の依頼を、済んだ状態にしたリストを返す。
export function markPreviousDone(timeline: Timeline): Timeline {
  return updateLast(timeline, "waiting", "done");
}

// answerText は、ask の action への回答 answer を、タイムラインに表示する文に変換して返す。
export function answerText(action: Action, answer: Answer): string {
  if (answer.option !== undefined) return action.options?.[answer.option]?.label ?? "";
  return answer.text ?? "";
}

// updateLast は、状態が from の最後の操作を、to の状態にしたリストを返す。
function updateLast(timeline: Timeline, from: CardStatus, to: CardStatus): Timeline {
  for (let index = timeline.length - 1; index >= 0; index--) {
    const entry = timeline[index];
    if (entry?.kind === "action" && entry.status === from) {
      return timeline.map((each, i) => (i === index ? { ...entry, status: to } : each));
    }
  }
  return timeline;
}

// capped は、timeline の件数を上限に収めたリストを返す。
function capped(timeline: Timeline): Timeline {
  return timeline.length > maxTimelineEntries ? timeline.slice(-maxTimelineEntries) : timeline;
}
