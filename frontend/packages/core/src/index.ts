import { createElement, render } from "preact";
import { createHttpRunApi } from "#/adapter/api/http-run-api.ts";
import { createPageReader } from "#/adapter/create-page-reader.ts";
import { createDomActionExecutor } from "#/adapter/dom/dom-action-executor.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import { createValidatingLayoutStore } from "#/adapter/layout/validating-layout-store.ts";
import { createValidatingSessionStore } from "#/adapter/session/validating-session-store.ts";
import { createLayoutController, type PanelLayout, type RawLayoutStore } from "#/model/panel-layout.ts";
import { createRunController } from "#/model/run-controller.ts";
import type { RawSessionStore } from "#/model/session-store.ts";
import { App } from "#/ui/app.tsx";

export type { PanelLayout, RawLayoutStore } from "#/model/panel-layout.ts";
export type { RawSessionStore, Session } from "#/model/session-store.ts";

// AnnaiOptions は、coreを動かす側が createAnnai に渡すものを表す。
export type AnnaiOptions = Readonly<{
  // container は、UI を描く要素を表す。annai の Shadow Root の中に置く。
  container: Element;
  // apiBaseUrl は、annai API の URL を表す。
  apiBaseUrl: string;
  // fetch は、annai API にリクエストを送る関数を表す。
  fetch: typeof globalThis.fetch;
  // sessionStore は、ページが変わっても Run を続けるための保存先を表す。
  // 読んだ値は core が検証し、形が合わなければ消す。
  sessionStore: RawSessionStore;
  // layoutStore は、ページが変わってもパネルを同じ位置、大きさ、開閉で出すための保存先を表す。
  // 渡さなければ、ページが変わると既定の右下に戻る。読んだ値は core が検証する。
  layoutStore?: RawLayoutStore;
  // newId は、Idempotency-Key に使う ID を生成する。
  newId?: () => string;
}>;

// Annai は、起動した annai を表す。
export type Annai = Readonly<{
  // toggle は、パネルが開いていれば畳み、畳んでいれば開く。Run は続ける。
  toggle: () => void;
  // unmount は、annai の UI を消す。
  unmount: () => void;
}>;

// createAnnai は、依存を組み立ててUIを描き、保存した Run があれば続きから進める annai を生成する。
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
    executor: createDomActionExecutor({ elements, goBack: () => window.history.back() }),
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

// sleep は、window のタイマーで ms だけ待つ Promise を返す。
function sleep(window: Window, ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

// memoryLayoutStore は、ページが変わると消える、メモリの中の RawLayoutStore を生成する。
function memoryLayoutStore(): RawLayoutStore {
  let saved: PanelLayout | undefined;
  return {
    load: async () => saved,
    save: async (layout) => {
      saved = layout;
    },
  };
}
