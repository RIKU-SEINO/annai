import * as v from "valibot";
import { ToggleResponseSchema } from "#/messages.ts";

// originPattern は、ページの URL url のオリジンを表す権限のパターンを返す。http と https でなければ返さない。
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

// ToggleOrInjectDeps は、toggleOrInject が使う操作を表す。
export type ToggleOrInjectDeps = Readonly<{
  // sendToggle は、タブの content script にパネルの開閉を頼み、その返事を返す。
  sendToggle: () => Promise<unknown>;
  // inject は、タブに content script を入れる。
  inject: () => Promise<void>;
}>;

// toggleOrInject は、タブに annai がいればパネルを開閉し、いなければ content script を入れて、どちらをしたかを返す。
// content script がいないタブでは、sendToggle が失敗するか、開閉したという返事が来ない。
export async function toggleOrInject(deps: ToggleOrInjectDeps): Promise<"toggled" | "injected"> {
  try {
    if (v.is(ToggleResponseSchema, await deps.sendToggle())) return "toggled";
  } catch {
    // 受け取る content script がいないときは、入れる。
  }
  await deps.inject();
  return "injected";
}
