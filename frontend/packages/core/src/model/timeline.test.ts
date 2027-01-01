import { describe, expect, it } from "vitest";
import type { Action, Answer, StepResult } from "#/model/action.ts";
import {
  answerText,
  appendAction,
  appendAnswer,
  maxTimelineEntries,
  settleCurrent,
  type Timeline,
} from "#/model/timeline.ts";

const clickAction: Action = {
  type: "click",
  target: 3,
  label: "「契約情報」を押す",
  message: "契約情報を押してください",
};
const askAction: Action = {
  type: "ask",
  message: "どちらの住所ですか",
  options: [{ label: "自宅" }, { label: "会社", description: "勤務先" }],
};
const finishAction: Action = { type: "finish", message: "終わりました" };

describe("appendAction", () => {
  it.each<[string, Action, Timeline[number]]>([
    ["要素を表示する操作", clickAction, { kind: "action", action: clickAction, status: "current" }],
    ["質問", askAction, { kind: "action", action: askAction, status: "current" }],
    ["Run を終了する操作", finishAction, { kind: "action", action: finishAction, status: "done" }],
  ])("%sを追加したとき、最後に追加する", (_name, action, want) => {
    // Arrange
    const timeline: Timeline = [{ kind: "answer", text: "自宅" }];

    // Act
    const got = appendAction(timeline, action);

    // Assert
    expect(got).toEqual([...timeline, want]);
  });

  it("上限を超えたとき、古いエントリから除く", () => {
    // Arrange
    const timeline: Timeline = Array.from({ length: maxTimelineEntries }, (_, i) => ({
      kind: "answer",
      text: `${i}`,
    }));

    // Act
    const got = appendAction(timeline, finishAction);

    // Assert
    expect([got.length, got[0], got.at(-1)]).toEqual([
      maxTimelineEntries,
      { kind: "answer", text: "1" },
      { kind: "action", action: finishAction, status: "done" },
    ]);
  });
});

describe("appendAnswer", () => {
  it("回答を追加したとき、最後に追加する", () => {
    // Arrange
    const timeline = appendAction([], askAction);

    // Act
    const got = appendAnswer(timeline, "会社");

    // Assert
    expect(got).toEqual([...timeline, { kind: "answer", text: "会社" }]);
  });
});

describe("settleCurrent", () => {
  it.each<[StepResult]>([["done"], ["skipped"], ["failed"]])(
    "結果が%sのとき、表示中の操作をその状態にする",
    (result) => {
      // Arrange
      const timeline = appendAction(settleCurrent(appendAction([], clickAction), "done"), clickAction);

      // Act
      const got = settleCurrent(timeline, result);

      // Assert
      expect(got.map((entry) => (entry.kind === "action" ? entry.status : entry.kind))).toEqual(["done", result]);
    },
  );

  it("表示中の操作がないとき、そのまま返す", () => {
    // Arrange
    const timeline = appendAction([], finishAction);

    // Act
    const got = settleCurrent(timeline, "skipped");

    // Assert
    expect(got).toBe(timeline);
  });
});

describe("answerText", () => {
  it.each<[string, Answer, string]>([
    ["選択肢", { option: 1 }, "会社"],
    ["範囲外の選択肢", { option: 5 }, ""],
    ["自由記述の回答", { text: "実家" }, "実家"],
  ])("%sのとき、%sを返す", (_name, answer, want) => {
    // Arrange
    // Act
    const got = answerText(askAction, answer);

    // Assert
    expect(got).toBe(want);
  });
});
