import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { ElementIndex } from "#/adapter/element-index.ts";
import { createPageAgentReader } from "#/adapter/page-agent/page-agent-reader.ts";
import { describePageReaderContract, stubLayout } from "#/adapter/page-reader-contract.test-helper.ts";

// indexOf は、page-agent の出力の中で、text を含む要素のインデックスを返す。
function indexOf(content: string, text: string): number | undefined {
  const line = content.split("\n").find((l) => l.includes(text));
  const match = line === undefined ? null : /\[(\d+)\]/.exec(line);
  return match?.[1] === undefined ? undefined : Number(match[1]);
}

describePageReaderContract("createPageAgentReader", { format: "page-agent/1", create: createPageAgentReader, indexOf });

describe("createPageAgentReader", () => {
  let restoreLayout: () => void = () => {};
  beforeAll(() => {
    restoreLayout = stubLayout();
  });
  afterAll(() => restoreLayout());

  it("読み取ったとき、page-agent がインデックスを表示する枠が画面に残らない", async () => {
    // Arrange
    document.body.innerHTML = `<a href="/kakuu">架空のリンク</a>`;
    const reader = createPageAgentReader({
      document,
      elements: new ElementIndex(),
      ownRoot: document.createElement("div"),
    });

    // Act
    await reader.read();

    // Assert
    expect(document.getElementById("playwright-highlight-container")?.childElementCount ?? 0).toBe(0);
  });
});
