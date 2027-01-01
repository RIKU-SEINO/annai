import type { ElementIndex } from "#/adapter/element-index.ts";
import type { ActionExecutor } from "#/model/action-executor.ts";

// DomActionExecutorOptions は、createDomActionExecutor の設定を表す。
export type DomActionExecutorOptions = Readonly<{
  // elements は、要素のインデックスから操作の対象の要素を引く対応を表す。
  elements: ElementIndex;
  // window は、スクロールとブラウザの履歴の移動に使うウィンドウを表す。
  window: Window;
}>;

// scrollMargin は、スクロールした後の、要素と表示領域の端の間隔を px で表す。
const scrollMargin = 24;

// scrollTimeoutMs は、スクロールの終了を待機する時間の上限を表す。
// scrollend が発生しない場合（スクロールする量がなかった、など）も処理を進めるため。
const scrollTimeoutMs = 1000;

// createDomActionExecutor は、画面の要素を DOM のイベントで操作する ActionExecutor を生成する。
export function createDomActionExecutor(options: DomActionExecutorOptions): ActionExecutor {
  const { elements, window } = options;
  // elementOf は、要素のインデックス target の要素を返す。
  const elementOf = (target: number | undefined): Element | undefined =>
    target === undefined ? undefined : elements.elementOf(target);
  return {
    reveal: async (targets) => {
      const found = targets.map((target) => elements.elementOf(target)).filter((each) => each !== undefined);
      const [first] = found;
      if (first === undefined) return;
      // スクロールできる要素の中にある場合は、先にその要素をスクロールし、表示領域の中での位置を確定させる。
      for (const container of scrollContainers(first, window)) {
        const view = container.getBoundingClientRect();
        const range = unionRect(found);
        container.scrollBy({
          left: scrollDelta(range.left - view.left, range.right - view.left, container.clientWidth),
          top: scrollDelta(range.top - view.top, range.bottom - view.top, container.clientHeight),
          behavior: "instant",
        });
      }
      const range = unionRect(found);
      const left = scrollDelta(range.left, range.right, window.innerWidth);
      const top = scrollDelta(range.top, range.bottom, window.innerHeight);
      if (left === 0 && top === 0) return;
      const ended = scrollEnd(window);
      window.scrollBy({ left, top, behavior: "smooth" });
      await ended;
    },
    execute: async (operation) => {
      switch (operation.kind) {
        case "back":
          window.history.back();
          return true;
        case "forward":
          window.history.forward();
          return true;
        case "click": {
          const element = elementOf(operation.target);
          if (!(element instanceof HTMLElement)) return false;
          click(element);
          return true;
        }
        case "input": {
          const element = elementOf(operation.target);
          if (!(element instanceof HTMLElement)) return false;
          return input(element, operation.value ?? "");
        }
        default: {
          const unhandled: never = operation.kind;
          return unhandled;
        }
      }
    },
  };
}

// Range は、表示領域の左上からの px で表した、要素を含む範囲を表す。
type Range = Readonly<{ left: number; top: number; right: number; bottom: number }>;

// unionRect は、elements をすべて含む範囲を返す。
function unionRect(elements: readonly Element[]): Range {
  const rects = elements.map((element) => element.getBoundingClientRect());
  return {
    left: Math.min(...rects.map((rect) => rect.left)),
    top: Math.min(...rects.map((rect) => rect.top)),
    right: Math.max(...rects.map((rect) => rect.right)),
    bottom: Math.max(...rects.map((rect) => rect.bottom)),
  };
}

// scrollDelta は、start から end までの範囲を、大きさ size の表示領域に収めるためにスクロールする量を返す。
export function scrollDelta(start: number, end: number, size: number): number {
  const first = scrollMargin;
  const last = size - scrollMargin;
  if (end - start > last - first || start < first) return start - first;
  if (end > last) return end - last;
  return 0;
}

// scrollContainers は、element の祖先のうち、スクロールできる要素を内側から順に返す。ページ全体は含まない。
function scrollContainers(element: Element, window: Window): Element[] {
  const containers: Element[] = [];
  const root = element.ownerDocument.scrollingElement;
  for (let parent = element.parentElement; parent !== null && parent !== root; parent = parent.parentElement) {
    const style = window.getComputedStyle(parent);
    const scrollable = /(auto|scroll)/.test(`${style.overflowX} ${style.overflowY}`);
    if (scrollable && (parent.scrollHeight > parent.clientHeight || parent.scrollWidth > parent.clientWidth)) {
      containers.push(parent);
    }
  }
  return containers;
}

// scrollEnd は、window のスクロールが終わるか、上限の時間が過ぎると解決する Promise を返す。
function scrollEnd(window: Window): Promise<void> {
  return new Promise((resolve) => {
    const done = (): void => {
      window.clearTimeout(timer);
      window.removeEventListener("scrollend", done);
      resolve();
    };
    const timer = window.setTimeout(done, scrollTimeoutMs);
    window.addEventListener("scrollend", done, { once: true });
  });
}

// click は、利用者がクリックしたときと同じ順番で、element にイベントを dispatch する。
// click のみを dispatch すると、pointerdown や mousedown で動くサイトのコンポーネントが反応しない。
function click(element: HTMLElement): void {
  const init = { bubbles: true, cancelable: true, composed: true };
  element.dispatchEvent(new PointerEvent("pointerdown", init));
  element.dispatchEvent(new MouseEvent("mousedown", init));
  element.focus();
  element.dispatchEvent(new PointerEvent("pointerup", init));
  element.dispatchEvent(new MouseEvent("mouseup", init));
  element.click();
}

// input は、element の値を value にし、input と change のイベントを dispatch して、成功したかを返す。
function input(element: HTMLElement, value: string): boolean {
  if (element instanceof HTMLSelectElement) {
    const option = [...element.options].find((o) => o.label === value || o.text === value || o.value === value);
    if (option === undefined) return false;
    element.value = option.value;
  } else if (element instanceof HTMLInputElement && (element.type === "radio" || element.type === "checkbox")) {
    click(element);
    return true;
  } else if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    setNativeValue(element, value);
  } else {
    return false;
  }
  element.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  element.dispatchEvent(new Event("change", { bubbles: true }));
  return true;
}

// setNativeValue は、element の値を、ページのフレームワークが変更を検知できる方法で value にする。
// React などは value のセッターを置き換えるため、元のセッターを呼ばないと変更を検知しない。
function setNativeValue(element: HTMLInputElement | HTMLTextAreaElement, value: string): void {
  const prototype = element instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(prototype, "value")?.set;
  if (setter === undefined) {
    element.value = value;
    return;
  }
  setter.call(element, value);
}
