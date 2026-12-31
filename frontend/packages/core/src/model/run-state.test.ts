import { describe, expect, it } from "vitest";
import type { Action } from "#/model/action.ts";
import { acceptedInput, type InputKind, type RunState } from "#/model/run-state.ts";

const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B" }] };
const click: Action = { type: "click", target: 1, label: "ここ", message: "押して" };

describe("acceptedInput", () => {
  it.each<[string, RunState, InputKind]>([
    ["idle", { phase: "idle" }, "goal"],
    ["ask を示している", { phase: "showing", action: ask, timeline: [] }, "answer"],
    ["click を示している", { phase: "showing", action: click, timeline: [] }, "none"],
    ["sending", { phase: "sending", timeline: [] }, "none"],
    ["ended", { phase: "ended", action: { type: "finish", message: "m" }, timeline: [] }, "none"],
    ["failed", { phase: "failed", problem: "network", canRetry: true, timeline: [] }, "none"],
  ])("%sのとき、%sを返す", (_name, state, want) => {
    // Arrange
    // Act
    const got = acceptedInput(state);

    // Assert
    expect(got).toBe(want);
  });
});
