import type { ElementIndex } from "#/adapter/element-index.ts";
import type { PageWatcher } from "#/model/page-watcher.ts";

// DomPageWatcherOptions は、createDomPageWatcher の設定を表す。
export type DomPageWatcherOptions = Readonly<{
  // elements は、要素のインデックスから監視する要素を引く対応を表す。
  elements: ElementIndex;
  // window は、URL を監視するウィンドウを表す。
  window: Window;
  // intervalMs は、URL を確かめる間隔を表す。
  intervalMs?: number;
}>;

// defaultIntervalMs は、URL を確かめる既定の間隔を表す。
const defaultIntervalMs = 500;

// fieldTypes は、クリックしても値を選ぶのみで、ページの変化として扱わない input の type を表す。
const fieldTypes: ReadonlySet<string> = new Set([
  "text",
  "email",
  "tel",
  "url",
  "number",
  "password",
  "search",
  "date",
  "datetime-local",
  "month",
  "time",
  "week",
  "color",
  "range",
  "file",
  "checkbox",
  "radio",
]);

// createDomPageWatcher は、URL の変化と、入力欄以外の要素のクリックを検知する PageWatcher を生成する。
// 依頼の対象の入力欄への入力は、複数の欄に入力する途中であることがあるため、変化として扱わない。
// TODO: ページ全体の変化を検知する処理に置き換える（agent-workflow の 9.）。
export function createDomPageWatcher(options: DomPageWatcherOptions): PageWatcher {
  const { elements, window } = options;
  const intervalMs = options.intervalMs ?? defaultIntervalMs;
  return {
    watch: (targets, onChanged) => {
      const startUrl = window.location.href;
      const clickable = targets
        .map((target) => elements.elementOf(target))
        .filter((element): element is HTMLElement => element instanceof HTMLElement && !isField(element));
      let stopped = false;
      // stop は、監視を解除する。
      const stop = (): void => {
        stopped = true;
        window.clearInterval(timer);
        window.removeEventListener("popstate", fire);
        window.removeEventListener("hashchange", fire);
        for (const element of clickable) element.removeEventListener("click", fire, { capture: true });
      };
      // fire は、監視を解除してから、onChanged を呼ぶ。
      function fire(): void {
        if (stopped) return;
        stop();
        onChanged();
      }
      const timer = window.setInterval(() => {
        if (window.location.href !== startUrl) fire();
      }, intervalMs);
      window.addEventListener("popstate", fire);
      window.addEventListener("hashchange", fire);
      for (const element of clickable) element.addEventListener("click", fire, { capture: true });
      return stop;
    },
  };
}

// isField は、element が値を入力するか選ぶ要素であるかを返す。
function isField(element: HTMLElement): boolean {
  if (element instanceof HTMLSelectElement || element instanceof HTMLTextAreaElement) return true;
  return element instanceof HTMLInputElement && fieldTypes.has(element.type);
}
