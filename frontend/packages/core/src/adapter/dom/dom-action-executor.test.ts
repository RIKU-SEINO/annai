import { beforeEach, describe, expect, it } from "vitest";
import { createDomActionExecutor } from "#/adapter/dom/dom-action-executor.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import type { Action } from "#/model/action.ts";

// setUp は、架空のページ html を描き、番号 0 に selector の要素を対応させた部品を生成する。
function setUp(html: string, selector: string) {
  document.body.innerHTML = html;
  const element = document.querySelector(selector);
  if (element === null) throw new Error("element not found");
  const elements = new ElementIndex();
  elements.replace(new Map([[0, element]]));
  const back = { count: 0 };
  const executor = createDomActionExecutor({ elements, goBack: () => back.count++ });
  return { executor, element, back };
}

describe("createDomActionExecutor", () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = () => {};
  });

  it("click のとき、要素を押して done を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    const clicks: string[] = [];
    element.addEventListener("click", () => clicks.push("click"));

    // Act
    const result = await executor.execute({ type: "click", target: 0, label: "ここ", message: "押して" });

    // Assert
    expect(result).toBe("done");
    expect(clicks).toEqual(["click"]);
  });

  it("input のとき、値を入れて input と change を送る", async () => {
    // Arrange
    const { executor, element } = setUp(`<input name="zip">`, "input");
    const events: string[] = [];
    element.addEventListener("input", () => events.push("input"));
    element.addEventListener("change", () => events.push("change"));

    // Act
    const result = await executor.execute({
      type: "input",
      target: 0,
      value: "100-0001",
      label: "ここ",
      message: "入れて",
    });

    // Assert
    expect(result).toBe("done");
    expect((element as HTMLInputElement).value).toBe("100-0001");
    expect(events).toEqual(["input", "change"]);
  });

  it.each([
    ["表示の文言", "大阪府", "osaka"],
    ["value", "tokyo", "tokyo"],
  ])("select に%sで入れるとき、その選択肢を選ぶ", async (_name, value, expected) => {
    // Arrange
    const html = `<select><option value="tokyo">東京都</option><option value="osaka">大阪府</option></select>`;
    const { executor, element } = setUp(html, "select");

    // Act
    const result = await executor.execute({ type: "input", target: 0, value, label: "ここ", message: "選んで" });

    // Assert
    expect(result).toBe("done");
    expect((element as HTMLSelectElement).value).toBe(expected);
  });

  it.each<[string, Action]>([
    ["select にない選択肢", { type: "input", target: 0, value: "京都府", label: "ここ", message: "選んで" }],
    ["番号の要素がない", { type: "click", target: 9, label: "ここ", message: "押して" }],
  ])("%sのとき、failed を返す", async (_name, action) => {
    // Arrange
    const { executor } = setUp(`<select><option>東京都</option></select>`, "select");

    // Act
    const result = await executor.execute(action);

    // Assert
    expect(result).toBe("failed");
  });

  it("要素がページから外れたとき、failed を返す", async () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    element.remove();

    // Act
    const result = await executor.execute({ type: "click", target: 0, label: "ここ", message: "押して" });

    // Assert
    expect(result).toBe("failed");
  });

  it("back のとき、前の画面に戻る", async () => {
    // Arrange
    const { executor, back } = setUp(`<p>架空</p>`, "p");

    // Act
    const result = await executor.execute({ type: "back", message: "戻って" });

    // Assert
    expect(result).toBe("done");
    expect(back.count).toBe(1);
  });

  it("見張っている要素を利用者が押したとき、知らせる", () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    const activated: string[] = [];
    executor.watch({ type: "click", target: 0, label: "ここ", message: "押して" }, () => activated.push("yes"));

    // Act
    (element as HTMLButtonElement).click();

    // Assert
    expect(activated).toEqual(["yes"]);
  });

  it("見張りをやめた後に押したとき、知らせない", () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    const activated: string[] = [];
    const stop = executor.watch({ type: "click", target: 0, label: "ここ", message: "押して" }, () =>
      activated.push("yes"),
    );
    stop();

    // Act
    (element as HTMLButtonElement).click();

    // Assert
    expect(activated).toEqual([]);
  });
});
