import { describe, expect, it } from "vitest";
import { defaultRetryAfterSeconds, parseRetryAfter, toAnnaiError } from "#/adapter/api/problem.ts";
import type { AnnaiError } from "#/model/annai-error.ts";

describe("toAnnaiError", () => {
  it.each<[string, AnnaiError["kind"]]>([
    ["/problems/run-not-found", "not-found"],
    ["/problems/run-ended", "not-found"],
    ["/problems/run-conflict", "conflict"],
    ["/problems/request-in-progress", "conflict"],
    ["/problems/internal", "retryable"],
    ["/problems/invalid-answer", "retryable"],
    ["/problems/page-too-large", "too-large"],
    ["/problems/request-too-large", "too-large"],
    ["/problems/limit-exceeded", "limit"],
    ["/problems/busy", "busy"],
    ["/problems/unavailable", "unavailable"],
  ])("type が %s のとき、kind が %s になる", (type, kind) => {
    // Arrange
    // Act
    const error = toAnnaiError(type, null);

    // Assert
    expect(error.kind).toBe(kind);
  });

  it.each([
    "/problems/invalid-request",
    "/problems/idempotency-key-missing",
    "/problems/idempotency-key-invalid",
    "/problems/idempotency-key-reused",
    "/problems/not-found",
    "/problems/method-not-allowed",
    "/problems/something-new",
  ])("type が %s のとき、throw する", (type) => {
    // Arrange
    // Act
    const act = () => toAnnaiError(type, null);

    // Assert
    expect(act).toThrow();
  });

  it("busy で Retry-After があるとき、その秒数を設定する", () => {
    // Arrange
    // Act
    const error = toAnnaiError("/problems/busy", "12");

    // Assert
    expect(error).toEqual({ kind: "busy", retryAfterSeconds: 12 });
  });
});

describe("parseRetryAfter", () => {
  it.each<[string | null, number]>([
    [null, defaultRetryAfterSeconds],
    ["", defaultRetryAfterSeconds],
    ["0", 0],
    [" 30 ", 30],
    ["soon", defaultRetryAfterSeconds],
    ["-5", defaultRetryAfterSeconds],
    ["Thu, 01 Jan 1970 00:00:00 GMT", 0],
  ])("値が %o のとき、%d を返す", (value, seconds) => {
    // Arrange
    // Act
    const got = parseRetryAfter(value);

    // Assert
    expect(got).toBe(seconds);
  });
});
