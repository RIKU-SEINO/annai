import type { ElementIndex } from "#/adapter/element-index.ts";
import type { IrreversibleGuard } from "#/model/irreversible-guard.ts";

// DomIrreversibleGuardOptions は、createDomIrreversibleGuard の設定を表す。
export type DomIrreversibleGuardOptions = Readonly<{
  // elements は、要素のインデックスから操作の対象の要素を引く対応を表す。
  elements: ElementIndex;
}>;

// createDomIrreversibleGuard は、フォームを送信するボタンの click を、元に戻せない操作のおそれがあると判定する IrreversibleGuard を生成する。
export function createDomIrreversibleGuard(options: DomIrreversibleGuardOptions): IrreversibleGuard {
  return {
    mayBeIrreversible: (operation) => {
      if (operation.kind !== "click" || operation.target === undefined) return false;
      const element = options.elements.elementOf(operation.target);
      return element !== undefined && submitsForm(element);
    },
  };
}

// submitsForm は、element をクリックすると、検索のフォーム以外のフォームを送信するかを返す。
export function submitsForm(element: Element): boolean {
  const control = element.closest("button, input");
  const form =
    (control instanceof HTMLButtonElement && control.type === "submit") ||
    (control instanceof HTMLInputElement && (control.type === "submit" || control.type === "image"))
      ? control.form
      : null;
  return form !== null && !isSearchForm(form);
}

// isSearchForm は、form が検索のフォームであるかを返す。
function isSearchForm(form: HTMLFormElement): boolean {
  return form.closest('[role="search"], search') !== null || form.querySelector('input[type="search"]') !== null;
}
