import { describe, expect, it } from "vitest";
import { createValidatingSessionStore, parseSession } from "#/adapter/session/validating-session-store.ts";
import type { RawSessionStore, Session } from "#/model/session-store.ts";

const page = {
  url: "https://shop.example/contract",
  title: "契約情報",
  format: "page-agent/1",
  content: "[1]<a >住所の変更 />",
};

// memoryStore は、値をそのまま保持する RawSessionStore と、削除した回数を返す。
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

const operate = { type: "operate", operation: { kind: "click", target: 1 }, label: "ここ", message: "押します" };
const ask = { type: "ask", message: "どちら？", options: [{ label: "自宅" }, { label: "会社" }] };
const finish = { type: "finish", message: "終わりました", outcome: "achieved" };

// continuing は、出来事 event を送信中の Session を返す。
function continuing(event: unknown): unknown {
  return {
    runId: "r1",
    shownStep: 2,
    step: {
      kind: "sending",
      request: { endpoint: "continue", key: "k2", runId: "r1", body: { base_step: 2, event, page } },
    },
  };
}

describe("parseSession", () => {
  it.each([
    [
      "開始するリクエストを送信中のとき",
      { step: { kind: "sending", request: { endpoint: "start", key: "k1", body: { goal: "住所を変えたい", page } } } },
    ],
    ["operate を実行する前のとき", { runId: "r1", shownStep: 1, step: { kind: "operating", action: operate } }],
    [
      "画面の変化を待っているとき",
      { runId: "r1", shownStep: 1, step: { kind: "settling", event: { type: "changed" } } },
    ],
    ["操作を表示しているとき", { runId: "r1", shownStep: 1, step: { kind: "showing", action: ask } }],
    [
      "実行せずに依頼した operate を表示しているとき",
      { runId: "r1", shownStep: 1, step: { kind: "showing", action: operate, confirm: true } },
    ],
    ["Run が終了したとき", { runId: "r1", shownStep: 3, step: { kind: "finished" } }],
    ["Run を中止したとき", { runId: "r1", shownStep: 3, step: { kind: "stopped" } }],
    [
      "タイムラインにすべての種類のエントリがあるとき",
      {
        runId: "r1",
        shownStep: 3,
        timeline: [
          { kind: "goal", text: "住所を変えたい" },
          { kind: "action", action: operate, status: "done" },
          { kind: "action", action: operate, status: "waiting", confirm: true },
          { kind: "action", action: ask, status: "done" },
          { kind: "answer", text: "自宅" },
          { kind: "action", action: operate, status: "skipped" },
          { kind: "action", action: operate, status: "failed" },
          { kind: "action", action: finish, status: "current" },
          { kind: "stopped" },
        ],
        step: { kind: "finished" },
      },
    ],
    ["操作の結果の出来事を送信中のとき", continuing({ type: "operated", succeeded: false })],
    ["取り消しの出来事を送信中のとき", continuing({ type: "cancelled" })],
    ["画面の変化の出来事を送信中のとき", continuing({ type: "changed" })],
    ["依頼が済んだ出来事を送信中のとき", continuing({ type: "completed" })],
    ["スキップの出来事を送信中のとき", continuing({ type: "skipped" })],
    ["選択肢の回答を送信中のとき", continuing({ type: "answered", answer: { option: 1 } })],
    ["自由記述の回答を送信中のとき", continuing({ type: "answered", answer: { text: "実家" } })],
    ["新しい目的を送信中のとき", continuing({ type: "goal", goal: "解約したい" })],
  ])("%sの形式が合うとき、Sessionを返す", (_, value) => {
    // act
    const session = parseSession(value);

    // assert
    expect(session).toEqual(value);
  });

  it.each([
    ["形式がまったく違うとき", "broken"],
    ["未知の段階のとき", { step: { kind: "waiting" } }],
    ["以前の形式の段階のとき", { runId: "r1", step: { kind: "ended", action: finish } }],
    ["shownStep が0のとき", { runId: "r1", shownStep: 0, step: { kind: "finished" } }],
    ["confirm が true 以外のとき", { runId: "r1", step: { kind: "showing", action: operate, confirm: false } }],
    ["保存した操作の形式が合わないとき", { runId: "r1", step: { kind: "operating", action: { type: "operate" } } }],
    ["未知の出来事のとき", { runId: "r1", step: { kind: "settling", event: { type: "maybe" } } }],
    ["operated に succeeded がないとき", { runId: "r1", step: { kind: "settling", event: { type: "operated" } } }],
    ["answered に answer がないとき", continuing({ type: "answered" })],
    [
      "base_step がないとき",
      {
        runId: "r1",
        step: {
          kind: "sending",
          request: { endpoint: "continue", key: "k2", runId: "r1", body: { event: { type: "changed" }, page } },
        },
      },
    ],
    [
      "タイムラインの状態が未知のとき",
      {
        timeline: [{ kind: "action", action: finish, status: "maybe" }],
        step: { kind: "finished" },
      },
    ],
    [
      "タイムラインのエントリの種類が未知のとき",
      { timeline: [{ kind: "note", text: "a" }], step: { kind: "finished" } },
    ],
    [
      "タイムラインが上限より長いとき",
      {
        timeline: Array.from({ length: 61 }, () => ({ kind: "answer", text: "a" })),
        step: { kind: "finished" },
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

  it("保存した操作に知らない type があるとき、要素のインデックスのない request に変換して返す", () => {
    // arrange
    const value = { runId: "r1", step: { kind: "showing", action: { type: "scroll", label: "下へ", message: "m" } } };

    // act
    const session = parseSession(value);

    // assert
    expect(session?.step).toEqual({ kind: "showing", action: { type: "request", label: "下へ", message: "m" } });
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
  it("形式が合わない値を読み込んだとき、undefinedを返して値を削除する", async () => {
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

  it("何も保存していないとき、削除せずにundefinedを返す", async () => {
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
