import { describe, expect, it } from "vitest";
import type { Action } from "#/model/action.ts";
import { acceptedInput, type InputKind, type RunState } from "#/model/run-state.ts";

const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B" }] };
const request: Action = { type: "request", targets: [1], message: "選んでください" };
const click: Action = { type: "operate", operation: { kind: "click", target: 1 }, label: "ここ", message: "押します" };

describe("acceptedInput", () => {
  it.each<[string, RunState, InputKind]>([
    ["idle", { phase: "idle" }, "goal"],
    ["finished", { phase: "finished", timeline: [] }, "goal"],
    ["stopped", { phase: "stopped", timeline: [] }, "goal"],
    ["ask の表示中", { phase: "showing", action: ask, confirm: false, timeline: [] }, "answer"],
    ["request の表示中", { phase: "showing", action: request, confirm: false, timeline: [] }, "none"],
    ["確認のための operate の表示中", { phase: "showing", action: click, confirm: true, timeline: [] }, "none"],
    ["operating", { phase: "operating", action: click, timeline: [] }, "none"],
    ["sending", { phase: "sending", timeline: [] }, "none"],
    ["failed", { phase: "failed", problem: "network", canRetry: true, timeline: [] }, "none"],
  ])("%sのとき、%sを返す", (_name, state, want) => {
    // Arrange
    // Act
    const got = acceptedInput(state);

    // Assert
    expect(got).toBe(want);
  });
});
