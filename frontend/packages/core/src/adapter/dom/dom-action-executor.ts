import type { ElementIndex } from "#/adapter/element-index.ts";
import type { Action } from "#/model/action.ts";
import type { ActionExecutor, ExecutionResult } from "#/model/action-executor.ts";

// DomActionExecutorOptions は、createDomActionExecutor の設定を表す。
export type DomActionExecutorOptions = Readonly<{
  // elements は、要素のインデックスから操作の対象の要素を引く対応を表す。
  elements: ElementIndex;
  // goBack は、前の画面に戻る。
  goBack: () => void;
}>;

// createDomActionExecutor は、画面の要素を DOM のイベントで操作する ActionExecutor を生成する。
export function createDomActionExecutor(options: DomActionExecutorOptions): ActionExecutor {
  const { elements } = options;
  return {
    execute: async (action: Action): Promise<ExecutionResult> => {
      if (action.type === "back") {
        options.goBack();
        return "done";
      }
      const element = action.target === undefined ? undefined : elements.elementOf(action.target);
      if (!(element instanceof HTMLElement)) return "failed";
      if (action.type === "click") {
        click(element);
        return "done";
      }
      if (action.type === "input") {
        return input(element, action.value ?? "");
      }
      return "failed";
    },
    watch: (action, onActivated) => {
      const element = action.target === undefined ? undefined : elements.elementOf(action.target);
      if (element === undefined) return () => {};
      const eventName = action.type === "input" ? "change" : "click";
      // listener は、利用者が要素を操作したことを onActivated で通知する。
      const listener = (): void => onActivated();
      element.addEventListener(eventName, listener, { capture: true, once: true });
      return () => element.removeEventListener(eventName, listener, { capture: true });
    },
  };
}

// click は、利用者がクリックしたときと同じ順番で、element にイベントを dispatch する。
// click だけを dispatch すると、pointerdown や mousedown で動くサイトのコンポーネントが反応しない。
function click(element: HTMLElement): void {
  element.scrollIntoView({ block: "center" });
  const init = { bubbles: true, cancelable: true, composed: true };
  element.dispatchEvent(new PointerEvent("pointerdown", init));
  element.dispatchEvent(new MouseEvent("mousedown", init));
  element.focus();
  element.dispatchEvent(new PointerEvent("pointerup", init));
  element.dispatchEvent(new MouseEvent("mouseup", init));
  element.click();
}

// input は、element の値を value にし、input と change のイベントを dispatch した結果を返す。
function input(element: HTMLElement, value: string): ExecutionResult {
  if (element instanceof HTMLSelectElement) {
    const option = [...element.options].find((o) => o.label === value || o.text === value || o.value === value);
    if (option === undefined) return "failed";
    element.value = option.value;
  } else if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    setNativeValue(element, value);
  } else {
    return "failed";
  }
  element.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  element.dispatchEvent(new Event("change", { bubbles: true }));
  return "done";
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
