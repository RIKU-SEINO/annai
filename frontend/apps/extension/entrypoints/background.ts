import * as v from "valibot";
import { browser } from "wxt/browser";
import { defineBackground } from "wxt/utils/define-background";
import { proxyFetch } from "#/background/fetch-proxy.ts";
import { originPattern, toggleOrInject } from "#/background/injection.ts";
import { apiBaseUrl } from "#/config.ts";
import { BackgroundRequestSchema, type ToggleRequest } from "#/messages.ts";
import { sessionKey, tabKeys } from "#/storage-key.ts";

// contentScriptFile は、タブに入れる content script のファイルを表す。
const contentScriptFile = "/content-scripts/content.js";

export default defineBackground(() => {
  const baseUrl = apiBaseUrl(import.meta.env.WXT_API_BASE_URL);
  // content script が Session を読めるように、入れる前に許可を済ませる。
  const storageReady = browser.storage.session
    .setAccessLevel({ accessLevel: "TRUSTED_AND_UNTRUSTED_CONTEXTS" })
    .catch(() => undefined);

  browser.action.onClicked.addListener((tab) => {
    const pattern = originPattern(tab.url);
    if (tab.id === undefined || pattern === undefined) return;
    // 権限の確認は、利用者の操作の中で、await より前に呼ぶ必要がある。
    void browser.permissions.request({ origins: [pattern] }).catch(() => false);
    const tabId = tab.id;
    const toggle: ToggleRequest = { type: "annai/toggle" };
    void storageReady.then(() =>
      toggleOrInject({ sendToggle: () => browser.tabs.sendMessage(tabId, toggle), inject: () => inject(tabId) }),
    );
  });

  browser.tabs.onUpdated.addListener((tabId, changeInfo, tab) => {
    if (changeInfo.status === "complete") void storageReady.then(() => reinject(tabId, tab.url));
  });

  browser.tabs.onRemoved.addListener((tabId) => {
    void browser.storage.session.remove(tabKeys(tabId));
  });

  browser.runtime.onMessage.addListener((message: unknown, sender, sendResponse) => {
    if (sender.id !== browser.runtime.id) return false;
    const parsed = v.safeParse(BackgroundRequestSchema, message);
    if (!parsed.success) return false;
    if (parsed.output.type === "annai/tab-id") {
      if (sender.tab?.id !== undefined) sendResponse({ tabId: sender.tab.id });
      return false;
    }
    void proxyFetch(parsed.output, baseUrl, fetch).then(sendResponse);
    return true;
  });
});

// inject は、タブ tabId に content script を入れる。入れられないページ（chrome:// など）では何もしない。
async function inject(tabId: number): Promise<void> {
  try {
    await browser.scripting.executeScript({ target: { tabId }, files: [contentScriptFile] });
  } catch (error) {
    console.error("annai: inject failed", error instanceof Error ? error.name : "unknown");
  }
}

// reinject は、Run を続けているタブ tabId のページが変わったとき、そのオリジンの権限があれば content script を入れ直す。
async function reinject(tabId: number, url: string | undefined): Promise<void> {
  const pattern = originPattern(url);
  if (pattern === undefined) return;
  const key = sessionKey(tabId);
  const stored = await browser.storage.session.get(key);
  if (stored[key] === undefined) return;
  if (!(await browser.permissions.contains({ origins: [pattern] }))) return;
  await inject(tabId);
}
