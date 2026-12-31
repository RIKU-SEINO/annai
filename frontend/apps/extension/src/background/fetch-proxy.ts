import type { FetchRequest, FetchResponse } from "#/messages.ts";

// forwardedHeaders は、content script に返す返答のヘッダーを表す。core が使うものだけを返す。
const forwardedHeaders = ["content-type", "retry-after"];

// isAllowedUrl は、url が annai API の URL baseUrl の下にあるかを返す。
export function isAllowedUrl(url: string, baseUrl: string): boolean {
  try {
    const target = new URL(url);
    const base = new URL(baseUrl);
    const basePath = base.pathname.endsWith("/") ? base.pathname : `${base.pathname}/`;
    return target.origin === base.origin && (target.pathname === base.pathname || target.pathname.startsWith(basePath));
  } catch {
    return false;
  }
}

// proxyFetch は、request を annai API に送り、その結果を返す。annai API の外への通信は断る。
// content script から直接送ると、ページのオリジンで CORS がかかるため、背景のスクリプトで送る。
export async function proxyFetch(
  request: FetchRequest,
  baseUrl: string,
  fetch: typeof globalThis.fetch,
): Promise<FetchResponse> {
  if (!isAllowedUrl(request.url, baseUrl)) return { ok: false, reason: "forbidden" };
  try {
    const response = await fetch(request.url, {
      method: request.method,
      headers: request.headers,
      ...(request.body === undefined ? {} : { body: request.body }),
    });
    const headers: Record<string, string> = {};
    for (const name of forwardedHeaders) {
      const value = response.headers.get(name);
      if (value !== null) headers[name] = value;
    }
    return { ok: true, status: response.status, headers, body: await response.text() };
  } catch {
    return { ok: false, reason: "network" };
  }
}
