import * as v from "valibot";
import { ToggleResponseSchema } from "#/messages.ts";

// originPattern は、ページの URL url のオリジンを表す権限のパターンを返す。
export function originPattern(url: string | undefined): string | undefined {
  if (url === undefined) return undefined;
  try {
    const parsed = new URL(url);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return undefined;
    return `${parsed.origin}/*`;
  } catch {
    return undefined;
  }
}

// ToggleOrInjectDeps は、toggleOrInject が使う関数を表す。
export type ToggleOrInjectDeps = Readonly<{
  // sendToggle は、タブの content script にパネルの開閉を依頼し、その応答を返す。
  sendToggle: () => Promise<unknown>;
  // inject は、タブに content script を注入する。
  inject: () => Promise<void>;
}>;

// toggleOrInject は、タブに content script があればパネルを開閉し、なければ content script を注入して、どちらを実行したかを返す。
// content script がないタブでは、sendToggle が失敗するか、開閉したという応答が返らない。
export async function toggleOrInject(deps: ToggleOrInjectDeps): Promise<"toggled" | "injected"> {
  try {
    if (v.is(ToggleResponseSchema, await deps.sendToggle())) return "toggled";
  } catch {
    // 受信する content script がないときは、注入する。
  }
  await deps.inject();
  return "injected";
}
