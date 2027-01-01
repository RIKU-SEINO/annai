import { type Action, type Answer, isEnding, type StepResult } from "#/model/action.ts";

// CardStatus は、タイムラインの操作の状態を表す。current は、表示中の操作を表す。
export type CardStatus = "current" | StepResult;

// TimelineEntry は、パネルに順に並べる1件のエントリを表す。
export type TimelineEntry =
  Readonly<{ kind: "action"; action: Action; status: CardStatus }> | Readonly<{ kind: "answer"; text: string }>;

// Timeline は、Run の中で annai が表示した操作と利用者の回答を、古い順に並べたリストを表す。
export type Timeline = readonly TimelineEntry[];

// maxTimelineEntries は、保持するエントリの件数の上限を表す。
export const maxTimelineEntries = 60;

// appendAction は、timeline の最後に action を追加したリストを返す。
// Run を終了する操作でなければ、追加した操作を表示中にする。
export function appendAction(timeline: Timeline, action: Action): Timeline {
  const status: CardStatus = isEnding(action.type) ? "done" : "current";
  return capped([...timeline, { kind: "action", action, status }]);
}

// appendAnswer は、timeline の最後に利用者の回答 text を追加したリストを返す。
export function appendAnswer(timeline: Timeline, text: string): Timeline {
  return capped([...timeline, { kind: "answer", text }]);
}

// settleCurrent は、表示中の操作を result の状態にしたリストを返す。
export function settleCurrent(timeline: Timeline, result: StepResult): Timeline {
  for (let index = timeline.length - 1; index >= 0; index--) {
    const entry = timeline[index];
    if (entry?.kind === "action" && entry.status === "current") {
      return timeline.map((each, i) => (i === index ? { ...entry, status: result } : each));
    }
  }
  return timeline;
}

// answerText は、ask の action への回答 answer を、タイムラインに表示する文に変換して返す。
export function answerText(action: Action, answer: Answer): string {
  if (answer.option !== undefined) return action.options?.[answer.option]?.label ?? "";
  return answer.text ?? "";
}

// capped は、timeline の件数を上限に収めたリストを返す。
function capped(timeline: Timeline): Timeline {
  return timeline.length > maxTimelineEntries ? timeline.slice(-maxTimelineEntries) : timeline;
}
