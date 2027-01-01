import { describe, expect, it } from "vitest";
import { createDomIrreversibleGuard } from "#/adapter/dom/dom-irreversible-guard.ts";
import { ElementIndex } from "#/adapter/element-index.ts";

// setUp は、架空のページ html を描画し、インデックス 0 に selector の要素を対応させた IrreversibleGuard を生成する。
function setUp(html: string, selector: string) {
  document.body.innerHTML = html;
  const element = document.querySelector(selector);
  if (element === null) throw new Error("element not found");
  const elements = new ElementIndex();
  elements.replace(new Map([[0, element]]));
  return createDomIrreversibleGuard({ elements });
}

describe("mayBeIrreversible", () => {
  it.each([
    ["フォームの中の type=submit のボタン", `<form><button type="submit">申し込む</button></form>`, "button", true],
    ["フォームの中の type のないボタン", `<form><button>申し込む</button></form>`, "button", true],
    ["フォームの中の input type=submit", `<form><input type="submit" value="確定"></form>`, "input", true],
    ["送信するボタンの中の要素", `<form><button><span>申し込む</span></button></form>`, "span", true],
    ["フォームの中の type=button のボタン", `<form><button type="button">戻る</button></form>`, "button", false],
    ["フォームの外の type のないボタン", `<button>開く</button>`, "button", false],
    [
      "role=search の中の検索のフォームのボタン",
      `<div role="search"><form><input name="q"><button>検索</button></form></div>`,
      "button",
      false,
    ],
    [
      "input type=search のある検索のフォームのボタン",
      `<form><input type="search" name="q"><button>検索</button></form>`,
      "button",
      false,
    ],
  ])("%sを click するとき、%s を返す", (_name, html, selector, want) => {
    // Arrange
    const guard = setUp(html, selector);

    // Act
    const got = guard.mayBeIrreversible({ kind: "click", target: 0 });

    // Assert
    expect(got).toBe(want);
  });

  it("フォームの中の入力欄に input するとき、false を返す", () => {
    // Arrange
    const guard = setUp(`<form><input name="zip"><button>申し込む</button></form>`, "input");

    // Act
    const got = guard.mayBeIrreversible({ kind: "input", target: 0, value: "100-0001" });

    // Assert
    expect(got).toBe(false);
  });

  it("インデックスの要素がない要素を click するとき、false を返す", () => {
    // Arrange
    const guard = setUp(`<form><button>申し込む</button></form>`, "button");

    // Act
    const got = guard.mayBeIrreversible({ kind: "click", target: 9 });

    // Assert
    expect(got).toBe(false);
  });
});
