import { describe, expect, it } from "vitest";
import type { Action, Answer } from "#/model/action.ts";
import {
  answerText,
  appendAction,
  appendEntry,
  type CardStatus,
  markPreviousDone,
  maxTimelineEntries,
  settleCurrent,
  type Timeline,
} from "#/model/timeline.ts";

const operateAction: Action = {
  type: "operate",
  operation: { kind: "click", target: 3 },
  label: "「契約情報」を押す",
  message: "契約情報を押します",
};
const requestAction: Action = { type: "request", targets: [4], label: "住所を入力する", message: "入力してください" };
const askAction: Action = {
  type: "ask",
  message: "どちらの住所ですか",
  options: [{ label: "自宅" }, { label: "会社", description: "勤務先" }],
};
const finishAction: Action = { type: "finish", message: "終わりました", outcome: "achieved" };

// statuses は、timeline の各エントリを、操作は状態に、それ以外は種類に変換したリストを返す。
function statuses(timeline: Timeline): string[] {
  return timeline.map((entry) => (entry.kind === "action" ? entry.status : entry.kind));
}

describe("appendAction", () => {
  it.each<[string, Action, boolean, Timeline[number]]>([
    ["operate", operateAction, false, { kind: "action", action: operateAction, status: "current" }],
    [
      "実行せずに依頼する operate",
      operateAction,
      true,
      { kind: "action", action: operateAction, status: "current", confirm: true },
    ],
    ["request", requestAction, false, { kind: "action", action: requestAction, status: "current" }],
    ["ask", askAction, false, { kind: "action", action: askAction, status: "current" }],
    ["finish", finishAction, false, { kind: "action", action: finishAction, status: "done" }],
  ])("%sを追加したとき、最後に追加する", (_name, action, confirm, want) => {
    // Arrange
    const timeline: Timeline = [{ kind: "goal", text: "住所を変えたい" }];

    // Act
    const got = appendAction(timeline, action, confirm);

    // Assert
    expect(got).toStrictEqual([...timeline, want]);
  });

  it("上限を超えたとき、古いエントリから除く", () => {
    // Arrange
    const timeline: Timeline = Array.from({ length: maxTimelineEntries }, (_, i) => ({
      kind: "answer",
      text: `${i}`,
    }));

    // Act
    const got = appendAction(timeline, finishAction, false);

    // Assert
    expect([got.length, got[0], got.at(-1)]).toEqual([
      maxTimelineEntries,
      { kind: "answer", text: "1" },
      { kind: "action", action: finishAction, status: "done" },
    ]);
  });
});

describe("appendEntry", () => {
  it.each<[string, Timeline[number]]>([
    ["目的", { kind: "goal", text: "解約したい" }],
    ["回答", { kind: "answer", text: "会社" }],
    ["中止", { kind: "stopped" }],
  ])("%sを追加したとき、最後に追加する", (_name, entry) => {
    // Arrange
    const timeline = appendAction([], askAction, false);

    // Act
    const got = appendEntry(timeline, entry);

    // Assert
    expect(got).toEqual([...timeline, entry]);
  });
});

describe("settleCurrent", () => {
  it.each<[Exclude<CardStatus, "current">]>([["waiting"], ["done"], ["skipped"], ["failed"]])(
    "%sにするとき、表示中の操作のみをその状態にする",
    (status) => {
      // Arrange
      const timeline = appendAction(
        settleCurrent(appendAction([], operateAction, false), "done"),
        requestAction,
        false,
      );

      // Act
      const got = settleCurrent(timeline, status);

      // Assert
      expect(statuses(got)).toEqual(["done", status]);
    },
  );

  it("confirm のある操作の状態を変えたとき、confirm を残す", () => {
    // Arrange
    const timeline = appendAction([], operateAction, true);

    // Act
    const got = settleCurrent(timeline, "waiting");

    // Assert
    expect(got).toEqual([{ kind: "action", action: operateAction, status: "waiting", confirm: true }]);
  });

  it("表示中の操作がないとき、同じリストを返す", () => {
    // Arrange
    const timeline = appendAction([], finishAction, false);

    // Act
    const got = settleCurrent(timeline, "skipped");

    // Assert
    expect(got).toBe(timeline);
  });
});

describe("markPreviousDone", () => {
  it("waiting の操作が2つあるとき、最後の操作のみを done にする", () => {
    // Arrange
    const waitingTwice = settleCurrent(
      appendAction(settleCurrent(appendAction([], requestAction, false), "waiting"), requestAction, false),
      "waiting",
    );
    const timeline = appendAction(waitingTwice, askAction, false);

    // Act
    const got = markPreviousDone(timeline);

    // Assert
    expect(statuses(got)).toEqual(["waiting", "done", "current"]);
  });

  it("waiting の操作がないとき、同じリストを返す", () => {
    // Arrange
    const timeline = appendAction([], operateAction, false);

    // Act
    const got = markPreviousDone(timeline);

    // Assert
    expect(got).toBe(timeline);
  });
});

describe("answerText", () => {
  it.each<[string, Answer, string]>([
    ["選択肢", { option: 1 }, "会社"],
    ["範囲外の選択肢", { option: 5 }, ""],
    ["自由記述の回答", { text: "実家" }, "実家"],
    ["空の回答", {}, ""],
  ])("%sのとき、%sを返す", (_name, answer, want) => {
    // Arrange
    // Act
    const got = answerText(askAction, answer);

    // Assert
    expect(got).toBe(want);
  });
});
