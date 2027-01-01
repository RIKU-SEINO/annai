import { createElement, render } from "preact";
import { createHttpRunApi } from "#/adapter/api/http-run-api.ts";
import { createPageReader } from "#/adapter/create-page-reader.ts";
import { createDomActionExecutor } from "#/adapter/dom/dom-action-executor.ts";
import { createDomIrreversibleGuard } from "#/adapter/dom/dom-irreversible-guard.ts";
import { createDomPageWatcher } from "#/adapter/dom/dom-page-watcher.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import { createValidatingLayoutStore } from "#/adapter/layout/validating-layout-store.ts";
import { createValidatingSessionStore } from "#/adapter/session/validating-session-store.ts";
import { createLayoutController, type PanelLayout, type RawLayoutStore } from "#/model/panel-layout.ts";
import { createRunController } from "#/model/run-controller.ts";
import type { RawSessionStore } from "#/model/session-store.ts";
import { App } from "#/ui/app.tsx";

export type { PanelLayout, RawLayoutStore } from "#/model/panel-layout.ts";
export type { RawSessionStore, Session } from "#/model/session-store.ts";

// AnnaiOptions は、core を組み込むアプリが createAnnai に渡す設定を表す。
export type AnnaiOptions = Readonly<{
  // container は、UI を描画する要素を表す。annai の Shadow Root の中に配置する。
  container: Element;
  // apiBaseUrl は、annai API の URL を表す。
  apiBaseUrl: string;
  // fetch は、annai API にリクエストを送信する関数を表す。
  fetch: typeof globalThis.fetch;
  // sessionStore は、ページが遷移しても Run を継続するための保存先を表す。
  // 読み込んだ値は core が検証し、形式が合わなければ削除する。
  sessionStore: RawSessionStore;
  // layoutStore は、ページが遷移してもパネルの状態を維持するための保存先を表す。
  // 渡さなければ、ページが遷移するとパネルは既定の状態に戻る。読み込んだ値は core が検証する。
  layoutStore?: RawLayoutStore;
  // newId は、Idempotency-Key に使う ID を生成する。
  newId?: () => string;
}>;

// Annai は、起動した annai のインスタンスを表す。
export type Annai = Readonly<{
  // toggle は、パネルが開いていれば折りたたみ、折りたたんでいれば開く。
  // 折りたたんだ場合も、Run は継続する。
  toggle: () => void;
  // unmount は、annai の UI をアンマウントする。
  unmount: () => void;
}>;

// createAnnai は、依存を組み立てて UI を描画し、保存した Run があれば続きから進める Annai を生成する。
export function createAnnai(options: AnnaiOptions): Annai {
  const { container } = options;
  const document = container.ownerDocument;
  const window = document.defaultView;
  if (window === null) throw new Error("container is not in a window");
  const root = container.getRootNode();
  const ownRoot = root instanceof ShadowRoot ? root.host : container;

  const elements = new ElementIndex();
  const controller = createRunController({
    pageReader: createPageReader("page-agent", { document, elements, ownRoot }),
    runApi: createHttpRunApi({ baseUrl: options.apiBaseUrl, fetch: options.fetch }),
    executor: createDomActionExecutor({ elements, window }),
    guard: createDomIrreversibleGuard({ elements }),
    watcher: createDomPageWatcher({ elements, window }),
    sessionStore: createValidatingSessionStore(options.sessionStore),
    newId: options.newId ?? (() => window.crypto.randomUUID()),
    wait: (ms) => sleep(window, ms),
  });

  const layout = createLayoutController(createValidatingLayoutStore(options.layoutStore ?? memoryLayoutStore()));

  render(createElement(App, { controller, layout, locator: elements }), container);
  void layout.restore();
  void controller.resume();
  return { toggle: () => layout.toggle(), unmount: () => render(null, container) };
}

// sleep は、window のタイマーで ms の間待機する Promise を返す。
function sleep(window: Window, ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

// memoryLayoutStore は、ページが遷移すると破棄される、メモリ上の RawLayoutStore を生成する。
function memoryLayoutStore(): RawLayoutStore {
  let saved: PanelLayout | undefined;
  return {
    load: async () => saved,
    save: async (layout) => {
      saved = layout;
    },
  };
}
