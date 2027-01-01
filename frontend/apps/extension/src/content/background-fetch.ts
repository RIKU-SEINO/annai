import * as v from "valibot";
import { type FetchRequest, type FetchResponse, FetchResponseSchema } from "#/messages.ts";

// nullBodyStatuses は、本文を含められないレスポンスのステータスを表す。
const nullBodyStatuses: ReadonlySet<number> = new Set([204, 205, 304]);

// toFetchRequest は、request を background scriptに送信するメッセージに変換して返す。
export async function toFetchRequest(request: Request): Promise<FetchRequest> {
  const method = request.method.toUpperCase();
  if (method !== "GET" && method !== "POST") throw new TypeError(`unsupported method: ${method}`);
  const headers: Record<string, string> = {};
  request.headers.forEach((value, name) => {
    headers[name] = value;
  });
  const body = method === "POST" ? await request.text() : undefined;
  return { type: "annai/fetch", url: request.url, method, headers, ...(body === undefined ? {} : { body }) };
}

// toResponse は、background scriptの応答 reply から Response を返す。通信に失敗したときは throw する。
export function toResponse(reply: FetchResponse): Response {
  if (!reply.ok) throw new TypeError(`background fetch failed: ${reply.reason}`);
  const body = nullBodyStatuses.has(reply.status) ? null : reply.body;
  return new Response(body, { status: reply.status, headers: reply.headers });
}

// createBackgroundFetch は、send で background scriptに依頼して annai API に送信する、fetch と同じシグネチャの関数を生成する。
// 通信に失敗したときは、fetch と同じく TypeError を throw する。
export function createBackgroundFetch(send: (message: FetchRequest) => Promise<unknown>): typeof globalThis.fetch {
  return async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const message = await toFetchRequest(new Request(input, init));
    const result = v.safeParse(FetchResponseSchema, await send(message));
    if (!result.success) throw new TypeError("background fetch returned an invalid reply");
    return toResponse(result.output);
  };
}
