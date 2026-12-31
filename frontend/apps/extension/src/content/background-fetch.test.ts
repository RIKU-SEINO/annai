import { describe, expect, it } from "vitest";
import { createBackgroundFetch, toFetchRequest, toResponse } from "#/content/background-fetch.ts";
import type { FetchRequest } from "#/messages.ts";

describe("toFetchRequest", () => {
  it("POSTのリクエストのとき、URLとヘッダーと本文をメッセージにする", async () => {
    // arrange
    const request = new Request("http://localhost:8080/runs", {
      method: "POST",
      headers: { "Idempotency-Key": "k1", "Content-Type": "application/json" },
      body: '{"goal":"g"}',
    });

    // act
    const message = await toFetchRequest(request);

    // assert
    expect(message).toEqual({
      type: "annai/fetch",
      url: "http://localhost:8080/runs",
      method: "POST",
      headers: { "idempotency-key": "k1", "content-type": "application/json" },
      body: '{"goal":"g"}',
    });
  });

  it("GETとPOST以外のとき、throwする", async () => {
    // arrange
    const request = new Request("http://localhost:8080/runs", { method: "DELETE" });

    // act
    const result = toFetchRequest(request);

    // assert
    await expect(result).rejects.toThrow(TypeError);
  });
});

describe("toResponse", () => {
  it("返答があるとき、ステータスとヘッダーと本文を持つResponseを返す", async () => {
    // act
    const response = toResponse({
      ok: true,
      status: 409,
      headers: { "content-type": "application/problem+json" },
      body: "{}",
    });

    // assert
    expect(response.status).toBe(409);
    expect(response.headers.get("content-type")).toBe("application/problem+json");
    expect(await response.text()).toBe("{}");
  });

  it("本文を持てないステータスのとき、本文のないResponseを返す", async () => {
    // act
    const response = toResponse({ ok: true, status: 204, headers: {}, body: "" });

    // assert
    expect(response.status).toBe(204);
    expect(response.body).toBeNull();
  });

  it.each(["forbidden", "network"] as const)("通信できなかった（%s）とき、TypeErrorをthrowする", (reason) => {
    // act
    const run = () => toResponse({ ok: false, reason });

    // assert
    expect(run).toThrow(TypeError);
  });
});

describe("createBackgroundFetch", () => {
  it("背景のスクリプトが返事をしたとき、送ったメッセージに対応するResponseを返す", async () => {
    // arrange
    const sent: FetchRequest[] = [];
    const fetch = createBackgroundFetch(async (message) => {
      sent.push(message);
      return { ok: true, status: 200, headers: { "content-type": "application/json" }, body: '{"run_id":"x"}' };
    });

    // act
    const response = await fetch("http://localhost:8080/runs", { method: "POST", body: "{}" });

    // assert
    expect(sent.map((message) => message.url)).toEqual(["http://localhost:8080/runs"]);
    expect(await response.json()).toEqual({ run_id: "x" });
  });

  it("返事の形が合わないとき、TypeErrorをthrowする", async () => {
    // arrange
    const fetch = createBackgroundFetch(async () => ({ status: "ok" }));

    // act
    const result = fetch("http://localhost:8080/runs", { method: "POST", body: "{}" });

    // assert
    await expect(result).rejects.toThrow(TypeError);
  });
});
