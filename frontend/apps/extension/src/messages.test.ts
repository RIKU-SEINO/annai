import * as v from "valibot";
import { describe, expect, it } from "vitest";
import { BackgroundRequestSchema, FetchResponseSchema } from "#/messages.ts";

describe("BackgroundRequestSchema", () => {
  it.each([
    ["タブのIDを問い合わせるとき", { type: "annai/tab-id" }, true],
    [
      "POSTで送信するとき",
      { type: "annai/fetch", url: "http://localhost:8080/runs", method: "POST", headers: {}, body: "{}" },
      true,
    ],
    ["知らない種類のとき", { type: "annai/other" }, false],
    [
      "使わないメソッドのとき",
      { type: "annai/fetch", url: "http://localhost:8080/runs", method: "DELETE", headers: {} },
      false,
    ],
    ["ヘッダーの値が文字列でないとき", { type: "annai/fetch", url: "u", method: "GET", headers: { a: 1 } }, false],
  ])("%s、%sを返す", (_, message, expected) => {
    // act
    const result = v.safeParse(BackgroundRequestSchema, message);

    // assert
    expect(result.success).toBe(expected);
  });
});

describe("FetchResponseSchema", () => {
  it.each([
    ["レスポンスがあるとき", { ok: true, status: 200, headers: {}, body: "" }, true],
    ["通信に失敗したとき", { ok: false, reason: "network" }, true],
    ["ステータスが範囲外のとき", { ok: true, status: 99, headers: {}, body: "" }, false],
    ["知らない理由のとき", { ok: false, reason: "timeout" }, false],
  ])("%s、%sを返す", (_, reply, expected) => {
    // act
    const result = v.safeParse(FetchResponseSchema, reply);

    // assert
    expect(result.success).toBe(expected);
  });
});
