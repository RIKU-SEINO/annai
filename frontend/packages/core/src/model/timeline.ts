import { type Action, type Answer, isEnding, type StepResult } from "#/model/action.ts";

// CardStatus は、タイムラインの操作の進み具合を表す。current は、いま示している操作を表す。
export type CardStatus = "current" | StepResult;

// TimelineEntry は、パネルに順に並べる1件を表す。
export type TimelineEntry =
  Readonly<{ kind: "action"; action: Action; status: CardStatus }> | Readonly<{ kind: "answer"; text: string }>;

// Timeline は、Run の中で annai が示した操作と利用者の答えを、古い順に並べたものを表す。
export type Timeline = readonly TimelineEntry[];

// maxTimelineEntries は、残す件数の上限を表す。超えたら古いものから除く。
export const maxTimelineEntries = 60;

// appendAction は、timeline の最後に action を足したものを返す。終わる操作でなければ、いま示している操作にする。
export function appendAction(timeline: Timeline, action: Action): Timeline {
  const status: CardStatus = isEnding(action.type) ? "done" : "current";
  return capped([...timeline, { kind: "action", action, status }]);
}

// appendAnswer は、timeline の最後に利用者の答え text を足したものを返す。
export function appendAnswer(timeline: Timeline, text: string): Timeline {
  return capped([...timeline, { kind: "answer", text }]);
}

// settleCurrent は、いま示している操作を result の進み具合にしたものを返す。示している操作がなければ timeline を返す。
export function settleCurrent(timeline: Timeline, result: StepResult): Timeline {
  for (let index = timeline.length - 1; index >= 0; index--) {
    const entry = timeline[index];
    if (entry?.kind === "action" && entry.status === "current") {
      return timeline.map((each, i) => (i === index ? { ...entry, status: result } : each));
    }
  }
  return timeline;
}

// answerText は、ask の action への答え answer を、タイムラインに出す文にして返す。
export function answerText(action: Action, answer: Answer): string {
  if (answer.option !== undefined) return action.options?.[answer.option]?.label ?? "";
  return answer.text ?? "";
}

// capped は、timeline の件数を上限に収めたものを返す。
function capped(timeline: Timeline): Timeline {
  return timeline.length > maxTimelineEntries ? timeline.slice(-maxTimelineEntries) : timeline;
}
