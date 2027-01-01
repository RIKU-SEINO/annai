import { beforeEach, describe, expect, it } from "vitest";
import { createDomActionExecutor } from "#/adapter/dom/dom-action-executor.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import type { Action } from "#/model/action.ts";

// setUp は、架空のページ html を描画し、インデックス 0 に selector の要素を対応させた ActionExecutor を生成する。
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

  it("click のとき、要素をクリックして done を返す", async () => {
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

  it("input のとき、値を設定して input と change を dispatch する", async () => {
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
  ])("select に%sで入力するとき、その選択肢を選択する", async (_name, value, expected) => {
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
    ["インデックスの要素がない", { type: "click", target: 9, label: "ここ", message: "押して" }],
  ])("%sのとき、failed を返す", async (_name, action) => {
    // Arrange
    const { executor } = setUp(`<select><option>東京都</option></select>`, "select");

    // Act
    const result = await executor.execute(action);

    // Assert
    expect(result).toBe("failed");
  });

  it("要素が DOM から削除されたとき、failed を返す", async () => {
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

  it("監視している要素を利用者がクリックしたとき、通知する", () => {
    // Arrange
    const { executor, element } = setUp(`<button>送る</button>`, "button");
    const activated: string[] = [];
    executor.watch({ type: "click", target: 0, label: "ここ", message: "押して" }, () => activated.push("yes"));

    // Act
    (element as HTMLButtonElement).click();

    // Assert
    expect(activated).toEqual(["yes"]);
  });

  it("監視を解除した後にクリックしたとき、通知しない", () => {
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
