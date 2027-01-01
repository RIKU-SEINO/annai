import { afterEach, describe, expect, it, vi } from "vitest";
import { createDomPageWatcher } from "#/adapter/dom/dom-page-watcher.ts";
import { ElementIndex } from "#/adapter/element-index.ts";

const startUrl = window.location.href;

// setUp は、架空のページ html を描画し、インデックス 0 に selector の要素を対応させた PageWatcher を生成する。
// URL を確かめる間隔は、テストを短くするため 10ms にする。
function setUp(html: string, selector: string) {
  document.body.innerHTML = html;
  const element = document.querySelector(selector);
  if (!(element instanceof HTMLElement)) throw new Error("element not found");
  const elements = new ElementIndex();
  elements.replace(new Map([[0, element]]));
  const watcher = createDomPageWatcher({ elements, window, intervalMs: 10 });
  const changes: string[] = [];
  const onChanged = (): void => {
    changes.push("changed");
  };
  return { watcher, element, changes, onChanged };
}

// sleep は、ms ミリ秒が過ぎると解決する Promise を返す。
function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

afterEach(() => {
  window.history.replaceState(null, "", startUrl);
});

describe("createDomPageWatcher", () => {
  it("入力欄以外の対象の要素を2回クリックしたとき、1回のみ通知する", () => {
    // Arrange
    const { watcher, element, changes, onChanged } = setUp(`<button>送る</button>`, "button");
    watcher.watch([0], onChanged);

    // Act
    element.click();
    element.click();

    // Assert
    expect(changes).toEqual(["changed"]);
  });

  it("対象のテキストの入力欄をクリックしたとき、通知しない", () => {
    // Arrange
    const { watcher, element, changes, onChanged } = setUp(`<input type="text" name="zip">`, "input");
    watcher.watch([0], onChanged);

    // Act
    element.click();

    // Assert
    expect(changes).toEqual([]);
  });

  it("popstate が発生したとき、通知する", () => {
    // Arrange
    const { watcher, changes, onChanged } = setUp(`<button>送る</button>`, "button");
    watcher.watch([0], onChanged);

    // Act
    window.dispatchEvent(new PopStateEvent("popstate"));

    // Assert
    expect(changes).toEqual(["changed"]);
  });

  it("popstate を発生させずに URL が変わったとき、URL を確かめる間隔の後に通知する", async () => {
    // Arrange
    const { watcher, changes, onChanged } = setUp(`<button>送る</button>`, "button");
    watcher.watch([0], onChanged);

    // Act
    window.history.pushState(null, "", "/moved");

    // Assert
    await vi.waitFor(() => expect(changes).toEqual(["changed"]));
  });

  it("監視を解除した後にクリックし、URL が変わったとき、通知しない", async () => {
    // Arrange
    const { watcher, element, changes, onChanged } = setUp(`<button>送る</button>`, "button");
    const stop = watcher.watch([0], onChanged);
    stop();

    // Act
    element.click();
    window.dispatchEvent(new PopStateEvent("popstate"));
    window.history.pushState(null, "", "/moved");
    await sleep(50);

    // Assert
    expect(changes).toEqual([]);
  });
});
