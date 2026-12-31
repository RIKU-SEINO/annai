import { describe, expect, it } from "vitest";
import { createValidatingSessionStore, parseSession } from "#/adapter/session/validating-session-store.ts";
import type { RawSessionStore, Session } from "#/model/session-store.ts";

const page = {
  url: "https://shop.example/contract",
  title: "契約情報",
  format: "page-agent/1",
  content: "[1]<a >住所の変更 />",
};

// memoryStore は、値をそのまま持つ RawSessionStore と、消した回数を返す。
function memoryStore(initial: unknown): { store: RawSessionStore; cleared: () => number; value: () => unknown } {
  let value = initial;
  let clears = 0;
  return {
    store: {
      load: async () => value,
      save: async (session: Session) => {
        value = session;
      },
      clear: async () => {
        value = undefined;
        clears += 1;
      },
    },
    cleared: () => clears,
    value: () => value,
  };
}

describe("parseSession", () => {
  it.each([
    [
      "結果を待っているとき",
      {
        runId: "r1",
        step: { kind: "showing", action: { type: "click", target: 1, label: "ここ", message: "押す" }, url: page.url },
      },
    ],
    [
      "送っている途中のとき",
      { step: { kind: "sending", request: { endpoint: "start", key: "k1", body: { goal: "住所を変えたい", page } } } },
    ],
    [
      "答えを送る途中のとき",
      {
        runId: "r1",
        step: {
          kind: "sending",
          request: {
            endpoint: "continue",
            key: "k2",
            runId: "r1",
            body: { result: "done", answer: { option: 1 }, page },
          },
        },
      },
    ],
    ["終わったとき", { runId: "r1", step: { kind: "ended", action: { type: "finish", message: "終わりました" } } }],
    [
      "タイムラインがあるとき",
      {
        runId: "r1",
        timeline: [
          {
            kind: "action",
            action: { type: "ask", message: "どちら？", options: [{ label: "自宅" }, { label: "会社" }] },
            status: "done",
          },
          { kind: "answer", text: "自宅" },
        ],
        step: { kind: "settling", result: "done" },
      },
    ],
  ])("%sの形が合うとき、Sessionを返す", (_, value) => {
    // act
    const session = parseSession(value);

    // assert
    expect(session).toBeDefined();
  });

  it.each([
    ["形がまったく違うとき", "broken"],
    ["知らない段階のとき", { step: { kind: "waiting" } }],
    ["結果の値を知らないとき", { runId: "r1", step: { kind: "settling", result: "maybe" } }],
    [
      "タイムラインの進み具合を知らないとき",
      {
        timeline: [{ kind: "action", action: { type: "finish", message: "m" }, status: "maybe" }],
        step: { kind: "settling", result: "done" },
      },
    ],
    [
      "タイムラインが上限より長いとき",
      {
        timeline: Array.from({ length: 61 }, () => ({ kind: "answer", text: "a" })),
        step: { kind: "settling", result: "done" },
      },
    ],
    [
      "保存した画面にパスワード欄が残っているとき",
      {
        step: {
          kind: "sending",
          request: {
            endpoint: "start",
            key: "k1",
            body: { goal: "g", page: { ...page, content: "<input type=password />" } },
          },
        },
      },
    ],
  ])("%s、undefinedを返す", (_, value) => {
    // act
    const session = parseSession(value);

    // assert
    expect(session).toBeUndefined();
  });

  it("保存した画面のURLにクエリがあるとき、クエリを除いて返す", () => {
    // arrange
    const value = {
      step: {
        kind: "sending",
        request: {
          endpoint: "start",
          key: "k1",
          body: { goal: "g", page: { ...page, url: "https://shop.example/a?token=x#f" } },
        },
      },
    };

    // act
    const session = parseSession(value);

    // assert
    expect(session?.step.kind === "sending" && session.step.request.body.page.url).toBe("https://shop.example/a");
  });
});

describe("createValidatingSessionStore", () => {
  it("形が合わない値を読んだとき、undefinedを返して値を消す", async () => {
    // arrange
    const memory = memoryStore({ step: { kind: "waiting" } });
    const store = createValidatingSessionStore(memory.store);

    // act
    const session = await store.load();

    // assert
    expect(session).toBeUndefined();
    expect(memory.cleared()).toBe(1);
    expect(memory.value()).toBeUndefined();
  });

  it("何も保存していないとき、消さずにundefinedを返す", async () => {
    // arrange
    const memory = memoryStore(undefined);
    const store = createValidatingSessionStore(memory.store);

    // act
    const session = await store.load();

    // assert
    expect(session).toBeUndefined();
    expect(memory.cleared()).toBe(0);
  });
});
