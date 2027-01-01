import { describe, expect, it } from "vitest";
import { createHttpRunApi } from "#/adapter/api/http-run-api.ts";
import { toSendablePage } from "#/model/sendable-page.ts";

const page = toSendablePage({ url: "https://shop.example/", title: "架空商店", format: "page-agent/1", content: "" });
const runId = "3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70";
const finish = { type: "finish", message: "終わりました", outcome: "achieved" } as const;

// SentRequest は、フェイクの fetch が受け取ったリクエストを表す。
type SentRequest = Readonly<{ url: string; method: string; key: string | null; body: unknown }>;

// fakeFetch は、指定したレスポンス response を返し、受け取ったリクエストを sent に記録する fetch を返す。
function fakeFetch(response: () => Response) {
  const sent: SentRequest[] = [];
  const fetch: typeof globalThis.fetch = async (input) => {
    const request = input instanceof Request ? input : new Request(input);
    sent.push({
      url: request.url,
      method: request.method,
      key: request.headers.get("Idempotency-Key"),
      body: await request.json(),
    });
    return response();
  };
  return { fetch, sent };
}

// json は、本文 body とステータス status の JSON のレスポンスを返す。
function json(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  const contentType = status < 400 ? "application/json" : "application/problem+json";
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": contentType, ...headers } });
}

describe("createHttpRunApi", () => {
  it("Run を開始したとき、キーと本文を送信し、返った run_id、step、操作を返す", async () => {
    // Arrange
    const { fetch, sent } = fakeFetch(() => json({ run_id: runId, step: 1, action: finish }));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const outcome = await api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    expect(outcome).toEqual({ ok: true, value: { run_id: runId, step: 1, action: finish } });
    expect(sent).toEqual([
      { url: "https://api.example/runs", method: "POST", key: "key-1", body: { goal: "架空の目的", page } },
    ]);
  });

  it("Run を継続したとき、run_id をパスに含めて送信する", async () => {
    // Arrange
    const { fetch, sent } = fakeFetch(() => json({ run_id: runId, step: 3, action: finish }));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });
    const body = { base_step: 2, event: { type: "answered", answer: { option: 1 } }, page } as const;

    // Act
    await api.continueRun(runId, body, "key-2");

    // Assert
    expect(sent[0]?.url).toBe(`https://api.example/runs/${runId}/steps`);
    expect(sent[0]?.body).toEqual(body);
  });

  it.each([
    ["true", true],
    ["false", false],
  ])("previous_done が%sで返ったとき、その値を含めて返す", async (_name, previousDone) => {
    // Arrange
    const { fetch } = fakeFetch(() => json({ run_id: runId, step: 3, action: finish, previous_done: previousDone }));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const outcome = await api.continueRun(runId, { base_step: 2, event: { type: "completed" }, page }, "key-2");

    // Assert
    expect(outcome).toEqual({
      ok: true,
      value: { run_id: runId, step: 3, action: finish, previous_done: previousDone },
    });
  });

  it("未知の type が返ったとき、要素のインデックスのない request として返す", async () => {
    // Arrange
    const { fetch } = fakeFetch(() =>
      json({ run_id: runId, step: 1, action: { type: "scroll", target: 2, message: "下へ" } }),
    );
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const outcome = await api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    expect(outcome).toEqual({
      ok: true,
      value: { run_id: runId, step: 1, action: { type: "request", message: "下へ" } },
    });
  });

  it("busy が Retry-After 付きで返ったとき、待機する秒数を設定した busy を返す", async () => {
    // Arrange
    const problem = { type: "/problems/busy", title: "混んでいる", status: 503 };
    const { fetch } = fakeFetch(() => json(problem, 503, { "Retry-After": "7" }));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const outcome = await api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    expect(outcome).toEqual({ ok: false, error: { kind: "busy", retryAfterSeconds: 7 } });
  });

  it("通信に失敗したとき、network を返す", async () => {
    // Arrange
    const fetch: typeof globalThis.fetch = async () => {
      throw new TypeError("Failed to fetch");
    };
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const outcome = await api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    expect(outcome).toEqual({ ok: false, error: { kind: "network" } });
  });

  it("クライアントのエラーを表す type が返ったとき、throw する", async () => {
    // Arrange
    const problem = { type: "/problems/invalid-request", title: "誤り", status: 400 };
    const { fetch } = fakeFetch(() => json(problem, 400));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const act = api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    await expect(act).rejects.toThrow();
  });

  it("レスポンスの形式が合わないとき、throw する", async () => {
    // Arrange
    const { fetch } = fakeFetch(() => json({ run_id: "not-a-uuid", step: 1, action: finish }));
    const api = createHttpRunApi({ baseUrl: "https://api.example", fetch });

    // Act
    const act = api.startRun({ goal: "架空の目的", page }, "key-1");

    // Assert
    await expect(act).rejects.toThrow();
  });
});
