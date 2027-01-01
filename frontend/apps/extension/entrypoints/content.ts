import { createAnnai } from "@annai/core";
import * as v from "valibot";
import { browser } from "wxt/browser";
import { createShadowRootUi } from "wxt/utils/content-script-ui/shadow-root";
import { defineContentScript } from "wxt/utils/define-content-script";
import { apiBaseUrl } from "#/config.ts";
import { createBackgroundFetch } from "#/content/background-fetch.ts";
import { createTabLayoutStore } from "#/content/tab-layout-store.ts";
import { createTabSessionStore } from "#/content/tab-session-store.ts";
import { TabIdResponseSchema, ToggleRequestSchema, type ToggleResponse } from "#/messages.ts";

// hostName は、annai の Shadow Root をアタッチする要素の名前を表す。
const hostName = "annai-root";

export default defineContentScript({
  registration: "runtime",
  matches: [],
  cssInjectionMode: "manual",
  async main(ctx) {
    if (document.querySelector(hostName) !== null) return;
    const { tabId } = v.parse(TabIdResponseSchema, await browser.runtime.sendMessage({ type: "annai/tab-id" }));
    const ui = await createShadowRootUi(ctx, {
      name: hostName,
      position: "inline",
      anchor: "body",
      append: "last",
      // GitHub などのサイトのキーボードショートカットが、パネルへのキー入力を横取りしないようにする。
      isolateEvents: ["keydown", "keyup", "keypress"],
      onMount: (container) =>
        createAnnai({
          container,
          apiBaseUrl: apiBaseUrl(import.meta.env.WXT_API_BASE_URL),
          fetch: createBackgroundFetch((message) => browser.runtime.sendMessage(message)),
          sessionStore: createTabSessionStore(browser.storage.session, tabId),
          layoutStore: createTabLayoutStore(browser.storage.session, tabId),
        }),
      onRemove: (annai) => annai?.unmount(),
    });
    ui.mount();
    browser.runtime.onMessage.addListener((message: unknown, sender, sendResponse) => {
      if (sender.id !== browser.runtime.id || !v.is(ToggleRequestSchema, message)) return false;
      ui.mounted?.toggle();
      const response: ToggleResponse = { toggled: true };
      sendResponse(response);
      return false;
    });
  },
});
