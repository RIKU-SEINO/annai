import * as v from "valibot";

// TabIdRequestSchema は、content script が自分のタブの番号を聞くメッセージを検証する。
export const TabIdRequestSchema = v.object({ type: v.literal("annai/tab-id") });

// TabIdResponseSchema は、タブの番号の返事を検証する。
export const TabIdResponseSchema = v.object({ tabId: v.pipe(v.number(), v.integer(), v.minValue(0)) });

// FetchRequestSchema は、content script が背景のスクリプトに API への通信を頼むメッセージを検証する。
export const FetchRequestSchema = v.object({
  type: v.literal("annai/fetch"),
  url: v.string(),
  method: v.picklist(["GET", "POST"]),
  headers: v.record(v.string(), v.string()),
  body: v.exactOptional(v.string()),
});

// FetchResponseSchema は、背景のスクリプトが返す通信の結果を検証する。
export const FetchResponseSchema = v.variant("ok", [
  v.object({
    ok: v.literal(true),
    status: v.pipe(v.number(), v.integer(), v.minValue(200), v.maxValue(599)),
    headers: v.record(v.string(), v.string()),
    body: v.string(),
  }),
  v.object({ ok: v.literal(false), reason: v.picklist(["forbidden", "network"]) }),
]);

// ToggleRequestSchema は、背景のスクリプトが content script にパネルの開閉を頼むメッセージを検証する。
export const ToggleRequestSchema = v.object({ type: v.literal("annai/toggle") });

// ToggleResponseSchema は、content script がパネルを開閉したという返事を検証する。
export const ToggleResponseSchema = v.object({ toggled: v.literal(true) });

// BackgroundRequestSchema は、背景のスクリプトが受け取るメッセージを検証する。
export const BackgroundRequestSchema = v.variant("type", [TabIdRequestSchema, FetchRequestSchema]);

// ToggleRequest は、パネルの開閉を頼むメッセージを表す。
export type ToggleRequest = v.InferOutput<typeof ToggleRequestSchema>;

// ToggleResponse は、パネルを開閉したという返事を表す。
export type ToggleResponse = v.InferOutput<typeof ToggleResponseSchema>;

// FetchRequest は、API への通信を頼むメッセージを表す。
export type FetchRequest = v.InferOutput<typeof FetchRequestSchema>;

// FetchResponse は、通信の結果のメッセージを表す。
export type FetchResponse = v.InferOutput<typeof FetchResponseSchema>;

// BackgroundRequest は、背景のスクリプトが受け取るメッセージを表す。
export type BackgroundRequest = v.InferOutput<typeof BackgroundRequestSchema>;
