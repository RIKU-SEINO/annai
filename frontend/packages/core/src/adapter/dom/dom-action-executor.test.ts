import { afterEach, describe, expect, it, vi } from "vitest";
import { createDomActionExecutor, scrollDelta } from "#/adapter/dom/dom-action-executor.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import type { Operation } from "#/model/action.ts";

// setUp は、架空のページ html を描画し、インデックス 0 に selector の要素を対応させた ActionExecutor を生成する。
function setUp(html: string, selector: string) {
  document.body.innerHTML = html;
  const element = document.querySelector(selector);
  if (element === null) throw new Error("element not found");
  const elements = new ElementIndex();
  elements.replace(new Map([[0, element]]));
  const executor = createDomActionExecutor({ elements, window });
  return { executor, element };
}

// placeAt は、element の表示領域の中での位置を、左端 100px、幅 100px、上端 top、下端 bottom にする。
function placeAt(element: Element, top: number, bottom: number): void {
  vi.spyOn(element, "getBoundingClientRect").mockReturnValue(
    DOMRect.fromRect({ x: 100, y: top, width: 100, height: bottom - top }),
  );
}

// stubScrollBy は、window.scrollBy を、呼ばれた引数を記録して scrollend を dispatch する関数に置き換え、記録を返す。
function stubScrollBy(): ScrollToOptions[] {
  const calls: ScrollToOptions[] = [];
  vi.spyOn(window, "scrollBy").mockImplementation((options?: ScrollToOptions | number) => {
    if (typeof options === "object") calls.push(options);
    window.dispatchEvent(new Event("scrollend"));
  });
  return calls;
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("execute", () => {
  it("click のとき、要素をクリックして true を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    const events: string[] = [];
    for (const type of ["pointerdown", "mousedown", "pointerup", "mouseup", "click"]) {
      element.addEventListener(type, () => events.push(type));
    }

    // Act
    const result = await executor.execute({ kind: "click", target: 0 });

    // Assert
    expect(result).toBe(true);
    expect(events).toEqual(["pointerdown", "mousedown", "pointerup", "mouseup", "click"]);
  });

  it("テキストの入力欄に input のとき、値を設定して input と change を dispatch し、true を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<input name="zip">`, "input");
    const events: string[] = [];
    element.addEventListener("input", () => events.push("input"));
    element.addEventListener("change", () => events.push("change"));

    // Act
    const result = await executor.execute({ kind: "input", target: 0, value: "100-0001" });

    // Assert
    expect(result).toBe(true);
    expect((element as HTMLInputElement).value).toBe("100-0001");
    expect(events).toEqual(["input", "change"]);
  });

  it("textarea に input のとき、値を設定して true を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<textarea></textarea>`, "textarea");

    // Act
    const result = await executor.execute({ kind: "input", target: 0, value: "架空の問い合わせ" });

    // Assert
    expect(result).toBe(true);
    expect((element as HTMLTextAreaElement).value).toBe("架空の問い合わせ");
  });

  it.each([
    ["表示の文言", "大阪府", "osaka"],
    ["value", "tokyo", "tokyo"],
  ])("select に%sで input のとき、その選択肢を選択する", async (_name, value, expected) => {
    // Arrange
    const html = `<select><option value="tokyo">東京都</option><option value="osaka">大阪府</option></select>`;
    const { executor, element } = setUp(html, "select");

    // Act
    const result = await executor.execute({ kind: "input", target: 0, value });

    // Assert
    expect(result).toBe(true);
    expect((element as HTMLSelectElement).value).toBe(expected);
  });

  it.each([["radio"], ["checkbox"]])("%s に input のとき、要素を選択して true を返す", async (type) => {
    // Arrange
    const { executor, element } = setUp(`<input type="${type}" value="home">`, "input");

    // Act
    const result = await executor.execute({ kind: "input", target: 0, value: "home" });

    // Assert
    expect(result).toBe(true);
    expect((element as HTMLInputElement).checked).toBe(true);
  });

  it.each<[string, Operation]>([
    ["back", { kind: "back" }],
    ["forward", { kind: "forward" }],
  ])("%s のとき、ブラウザの履歴を移動して true を返す", async (kind, operation) => {
    // Arrange
    const { executor } = setUp(`<p>架空</p>`, "p");
    const moved: string[] = [];
    vi.spyOn(window.history, "back").mockImplementation(() => moved.push("back"));
    vi.spyOn(window.history, "forward").mockImplementation(() => moved.push("forward"));

    // Act
    const result = await executor.execute(operation);

    // Assert
    expect(result).toBe(true);
    expect(moved).toEqual([kind]);
  });

  it.each<[string, Operation]>([
    ["select にない選択肢に input の", { kind: "input", target: 0, value: "京都府" }],
    ["インデックスの要素がない要素を click の", { kind: "click", target: 9 }],
    ["インデックスの要素がない要素に input の", { kind: "input", target: 9, value: "東京都" }],
  ])("%sとき、false を返す", async (_name, operation) => {
    // Arrange
    const { executor } = setUp(`<select><option>東京都</option></select>`, "select");

    // Act
    const result = await executor.execute(operation);

    // Assert
    expect(result).toBe(false);
  });

  it("要素が DOM から削除されたとき、false を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    element.remove();

    // Act
    const result = await executor.execute({ kind: "click", target: 0 });

    // Assert
    expect(result).toBe(false);
  });

  it("値を入力できない要素に input のとき、false を返す", async () => {
    // Arrange
    const { executor } = setUp(`<div>架空</div>`, "div");

    // Act
    const result = await executor.execute({ kind: "input", target: 0, value: "架空" });

    // Assert
    expect(result).toBe(false);
  });
});

describe("scrollDelta", () => {
  it.each([
    ["表示領域に収まっている", 100, 200, 0],
    ["表示領域の上にはみ出している", 10, 110, -14],
    ["表示領域の下にはみ出している", 700, 800, 56],
    ["表示領域より大きい", 300, 1100, 276],
    ["表示領域より大きく、上にはみ出している", -200, 1000, -224],
  ])("範囲が%sとき、%s を返す", (_name, start, end, want) => {
    // Arrange
    const size = 768;

    // Act
    const got = scrollDelta(start, end, size);

    // Assert
    expect(got).toBe(want);
  });
});

describe("reveal", () => {
  it("要素が表示領域に収まっているとき、スクロールしない", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    placeAt(element, 100, 140);
    const calls = stubScrollBy();

    // Act
    await executor.reveal([0]);

    // Assert
    expect(calls).toEqual([]);
  });

  it("要素が表示領域の下にはみ出しているとき、下端を表示領域に収める量だけスクロールする", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    placeAt(element, window.innerHeight + 100, window.innerHeight + 140);
    const calls = stubScrollBy();

    // Act
    await executor.reveal([0]);

    // Assert
    expect(calls).toEqual([{ left: 0, top: 164, behavior: "smooth" }]);
  });

  it("インデックスの要素がないとき、スクロールしない", async () => {
    // Arrange
    const { executor } = setUp(`<button>送る</button>`, "button");
    const calls = stubScrollBy();

    // Act
    await executor.reveal([9]);

    // Assert
    expect(calls).toEqual([]);
  });
});
