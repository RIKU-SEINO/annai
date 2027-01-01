import { describe, expect, it } from "vitest";
import { isAllowedUrl, proxyFetch } from "#/background/fetch-proxy.ts";
import type { FetchRequest } from "#/messages.ts";

const baseUrl = "http://localhost:8080";

// request は、url に送信する FetchRequest を返す。
function request(url: string): FetchRequest {
  return { type: "annai/fetch", url, method: "POST", headers: { "content-type": "application/json" }, body: "{}" };
}

describe("isAllowedUrl", () => {
  it.each([
    ["APIの配下のパスのとき", "http://localhost:8080/runs", true],
    ["APIの配下の深い階層のパスのとき", "http://localhost:8080/runs/abc/steps", true],
    ["ポートが違うとき", "http://localhost:9000/runs", false],
    ["ほかのサイトのとき", "https://evil.example/runs", false],
    ["URLとして解析できないとき", "not a url", false],
  ])("%s、%sを返す", (_, url, expected) => {
    // act
    const allowed = isAllowedUrl(url, baseUrl);

    // assert
    expect(allowed).toBe(expected);
  });

  it("APIのURLにパスがあるとき、その配下のみを許可する", () => {
    // act
    const results = [
      isAllowedUrl("https://api.example/annai/runs", "https://api.example/annai"),
      isAllowedUrl("https://api.example/annaix/runs", "https://api.example/annai"),
    ];

    // assert
    expect(results).toEqual([true, false]);
  });
});

describe("proxyFetch", () => {
  it("API以外のURLのとき、送信せずにforbiddenを返す", async () => {
    // arrange
    let calls = 0;
    const fetch = async (): Promise<Response> => {
      calls += 1;
      return new Response("{}");
    };

    // act
    const reply = await proxyFetch(request("https://evil.example/runs"), baseUrl, fetch);

    // assert
    expect(reply).toEqual({ ok: false, reason: "forbidden" });
    expect(calls).toBe(0);
  });

  it("レスポンスがあるとき、ステータスと本文と、Content-TypeとRetry-Afterのみを返す", async () => {
    // arrange
    const fetch = async (): Promise<Response> =>
      new Response('{"status":503}', {
        status: 503,
        headers: { "content-type": "application/problem+json", "retry-after": "5", "x-other": "1" },
      });

    // act
    const reply = await proxyFetch(request("http://localhost:8080/runs"), baseUrl, fetch);

    // assert
    expect(reply).toEqual({
      ok: true,
      status: 503,
      headers: { "content-type": "application/problem+json", "retry-after": "5" },
      body: '{"status":503}',
    });
  });

  it("通信に失敗したとき、networkを返す", async () => {
    // arrange
    const fetch = async (): Promise<Response> => {
      throw new TypeError("failed to fetch");
    };

    // act
    const reply = await proxyFetch(request("http://localhost:8080/runs"), baseUrl, fetch);

    // assert
    expect(reply).toEqual({ ok: false, reason: "network" });
  });
});
