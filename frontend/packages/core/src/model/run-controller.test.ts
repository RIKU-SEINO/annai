import { describe, expect, it } from "vitest";
import type { Action } from "#/model/action.ts";
import type { ActionExecutor, ExecutionResult } from "#/model/action-executor.ts";
import type { AnnaiError, Outcome } from "#/model/annai-error.ts";
import type { PageReader } from "#/model/page-reader.ts";
import type { ContinueRunBody, RunApi, RunResponse, StartRunBody } from "#/model/run-api.ts";
import { createRunController } from "#/model/run-controller.ts";
import { type RawPage, toSendablePage } from "#/model/sendable-page.ts";
import type { Session, SessionStore } from "#/model/session-store.ts";
import type { Timeline } from "#/model/timeline.ts";

const runId = "3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70";
const clickAction: Action = { type: "click", target: 3, label: "ここ", message: "契約情報を押してください" };
const finishAction: Action = { type: "finish", message: "終わりました" };
const askAction: Action = { type: "ask", message: "どちら？", options: [{ label: "A" }, { label: "B" }] };

// Call は、フェイクの API が受け取った呼び出しを表す。
type Call = Readonly<{ endpoint: "start" | "continue"; key: string; body: StartRunBody | ContinueRunBody }>;

// fakeApi は、outcomes を順に返し、呼び出しを calls に記録する RunApi を返す。
function fakeApi(outcomes: Outcome<RunResponse>[]) {
  const calls: Call[] = [];
  const next = (): Outcome<RunResponse> => outcomes.shift() ?? ok(finishAction);
  const api: RunApi = {
    startRun: async (body, key) => {
      calls.push({ endpoint: "start", key, body });
      return next();
    },
    continueRun: async (_runId, body, key) => {
      calls.push({ endpoint: "continue", key, body });
      return next();
    },
  };
  return { api, calls };
}

// ok は、action を返した成功の Outcome を返す。
function ok(action: Action): Outcome<RunResponse> {
  return { ok: true, value: { run_id: runId, action } };
}

// failure は、error で失敗した Outcome を返す。
function failure(error: AnnaiError): Outcome<RunResponse> {
  return { ok: false, error };
}

// fakeReader は、page を返す PageReader を返す。page はテストの途中で差し替えられる。
function fakeReader(initial: Partial<RawPage> = {}) {
  const current: { page: RawPage } = {
    page: { url: "https://shop.example/mypage?x=1", title: "会員トップ", format: "test/1", content: "", ...initial },
  };
  const reader: PageReader = { read: async () => current.page };
  return { reader, current };
}

// fakeExecutor は、result を返し、監視の登録を記録する ActionExecutor を返す。
function fakeExecutor(result: ExecutionResult = "done") {
  const executed: Action[] = [];
  const watchers: (() => void)[] = [];
  const executor: ActionExecutor = {
    execute: async (action) => {
      executed.push(action);
      return result;
    },
    watch: (_action, onActivated) => {
      watchers.push(onActivated);
      return () => {};
    },
  };
  return { executor, executed, watchers };
}

// fakeStore は、メモリに Session を保存する SessionStore を返す。
function fakeStore(initial?: Session) {
  const box: { session: Session | undefined } = { session: initial };
  const store: SessionStore = {
    load: async () => box.session,
    save: async (session) => {
      box.session = session;
    },
    clear: async () => {
      box.session = undefined;
    },
  };
  return { store, box };
}

// setUp は、フェイクを組み立てた RunController を生成する。
function setUp(
  options: {
    outcomes?: Outcome<RunResponse>[];
    page?: Partial<RawPage>;
    executorResult?: ExecutionResult;
    session?: Session;
  } = {},
) {
  const api = fakeApi(options.outcomes ?? []);
  const reader = fakeReader(options.page);
  const executor = fakeExecutor(options.executorResult);
  const store = fakeStore(options.session);
  const waits: number[] = [];
  let id = 0;
  const controller = createRunController({
    pageReader: reader.reader,
    runApi: api.api,
    executor: executor.executor,
    sessionStore: store.store,
    newId: () => `key-${++id}`,
    wait: async (ms) => {
      waits.push(ms);
    },
  });
  return { controller, api, reader, executor, store, waits };
}

// flush は、待機中の非同期の処理を進める。
async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
}

describe("createRunController", () => {
  it("Run を開始したとき、クエリを除いた画面を送信し、返った操作を表示して保存する", async () => {
    // Arrange
    const { controller, api, store } = setUp({ outcomes: [ok(clickAction)] });

    // Act
    await controller.start("請求書の送付先を変えたい");

    // Assert
    const timeline: Timeline = [{ kind: "action", action: clickAction, status: "current" }];
    expect(controller.getState()).toEqual({
      phase: "showing",
      action: clickAction,
      goal: "請求書の送付先を変えたい",
      timeline,
    });
    expect(api.calls).toHaveLength(1);
    expect(api.calls[0]?.key).toBe("key-1");
    expect(api.calls[0]?.body.page.url).toBe("https://shop.example/mypage");
    expect(store.box.session).toEqual({
      runId,
      goal: "請求書の送付先を変えたい",
      timeline,
      step: { kind: "showing", action: clickAction, url: "https://shop.example/mypage" },
    });
  });

  it.each<Action>([finishAction, { type: "unable", message: "できません" }])(
    "Run を終了する操作 %o が返ったとき、ended になる",
    async (action) => {
      // Arrange
      const { controller } = setUp({ outcomes: [ok(action)] });

      // Act
      await controller.start("架空の目的");

      // Assert
      expect(controller.getState()).toEqual({
        phase: "ended",
        action,
        goal: "架空の目的",
        timeline: [{ kind: "action", action, status: "done" }],
      });
    },
  );

  it("状態が変わったとき、登録した関数に通知する", async () => {
    // Arrange
    const { controller } = setUp({ outcomes: [ok(clickAction)] });
    const phases: string[] = [];
    controller.subscribe(() => phases.push(controller.getState().phase));

    // Act
    await controller.start("架空の目的");

    // Assert
    expect(phases).toEqual(["sending", "showing"]);
  });

  it.each<[AnnaiError, number]>([
    [{ kind: "conflict" }, 1000],
    [{ kind: "retryable" }, 1000],
    [{ kind: "network" }, 1000],
    [{ kind: "busy", retryAfterSeconds: 7 }, 7000],
  ])("%o で失敗した後に成功したとき、同じキーで再送する", async (error, firstWait) => {
    // Arrange
    const { controller, api, waits } = setUp({ outcomes: [failure(error), failure(error), ok(clickAction)] });

    // Act
    await controller.start("架空の目的");

    // Assert
    expect(api.calls.map((call) => call.key)).toEqual(["key-1", "key-1", "key-1"]);
    expect(waits[0]).toBe(firstWait);
    expect(controller.getState().phase).toBe("showing");
  });

  it("再送しても失敗し続けたとき、3回で停止し、再送できる failed になる", async () => {
    // Arrange
    const errors = Array.from({ length: 5 }, () => failure({ kind: "network" }));
    const { controller, api } = setUp({ outcomes: errors });

    // Act
    await controller.start("架空の目的");

    // Assert
    expect(api.calls).toHaveLength(4);
    expect(controller.getState()).toEqual({
      phase: "failed",
      problem: "network",
      canRetry: true,
      goal: "架空の目的",
      timeline: [],
    });
  });

  it("再送できる failed で retry したとき、同じキーで送信する", async () => {
    // Arrange
    const errors = Array.from({ length: 4 }, () => failure({ kind: "network" }));
    const { controller, api } = setUp({ outcomes: [...errors, ok(clickAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.retry();

    // Assert
    expect(api.calls.at(-1)?.key).toBe("key-1");
    expect(controller.getState().phase).toBe("showing");
  });

  it.each<AnnaiError>([{ kind: "too-large" }, { kind: "not-found" }, { kind: "limit" }, { kind: "unavailable" }])(
    "%o で失敗したとき、再送せずに保存した Run を削除する",
    async (error) => {
      // Arrange
      const { controller, api, store } = setUp({ outcomes: [failure(error)] });

      // Act
      await controller.start("架空の目的");

      // Assert
      expect(api.calls).toHaveLength(1);
      expect(controller.getState()).toEqual({
        phase: "failed",
        problem: error.kind,
        canRetry: false,
        goal: "架空の目的",
        timeline: [],
      });
      expect(store.box.session).toBeUndefined();
    },
  );

  it("画面にパスワード欄が残っているとき、送信せずに failed になる", async () => {
    // Arrange
    const { controller, api } = setUp({ page: { content: "[0]<input type=password />" } });

    // Act
    await controller.start("架空の目的");

    // Assert
    expect(api.calls).toHaveLength(0);
    expect(controller.getState()).toEqual({
      phase: "failed",
      problem: "unexpected",
      canRetry: false,
      goal: "架空の目的",
      timeline: [],
    });
  });

  it.each<[ExecutionResult, string]>([
    ["done", "done"],
    ["failed", "failed"],
  ])("代行の結果が %s のとき、result を %s にして新しいキーで継続する", async (executorResult, result) => {
    // Arrange
    const { controller, api, executor } = setUp({ outcomes: [ok(clickAction)], executorResult });
    await controller.start("架空の目的");

    // Act
    await controller.delegate();

    // Assert
    expect(executor.executed).toEqual([clickAction]);
    expect(api.calls[1]).toMatchObject({ endpoint: "continue", key: "key-2", body: { result } });
  });

  it("スキップしたとき、skipped で継続する", async () => {
    // Arrange
    const { controller, api } = setUp({ outcomes: [ok(clickAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.skip();

    // Assert
    expect(api.calls[1]?.body).toMatchObject({ result: "skipped" });
  });

  it("ask に回答したとき、done と回答を送信する", async () => {
    // Arrange
    const { controller, api } = setUp({ outcomes: [ok(askAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.answer({ option: 1 });

    // Assert
    expect(api.calls[1]?.body).toMatchObject({ result: "done", answer: { option: 1 } });
  });

  it("ask でないときに回答したとき、送信しない", async () => {
    // Arrange
    const { controller, api } = setUp({ outcomes: [ok(clickAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.answer({ text: "架空" });

    // Assert
    expect(api.calls).toHaveLength(1);
  });

  it("表示した要素を利用者がクリックしたとき、done で継続する", async () => {
    // Arrange
    const { controller, api, executor } = setUp({ outcomes: [ok(clickAction)] });
    await controller.start("架空の目的");

    // Act
    executor.watchers[0]?.();
    await flush();

    // Assert
    expect(api.calls[1]?.body).toMatchObject({ result: "done" });
  });

  it("送信中にページが遷移したとき、遷移先のページで同じキーで再送する", async () => {
    // Arrange
    const page = toSendablePage({ url: "https://shop.example/", title: "架空商店", format: "test/1", content: "" });
    const session: Session = {
      step: { kind: "sending", request: { endpoint: "start", key: "key-9", body: { goal: "架空の目的", page } } },
    };
    const { controller, api } = setUp({ outcomes: [ok(clickAction)], session });

    // Act
    await controller.resume();

    // Assert
    expect(api.calls[0]?.key).toBe("key-9");
    expect(controller.getState().phase).toBe("showing");
  });

  it.each<[string, Action, string, string]>([
    ["表示した要素がクリックされずにページが遷移した", clickAction, "https://shop.example/other", "skipped"],
    ["back の操作の後にページが遷移した", { type: "back", message: "戻って" }, "https://shop.example/prev", "done"],
    [
      "back の操作でページが遷移しなかった",
      { type: "back", message: "戻って" },
      "https://shop.example/mypage",
      "skipped",
    ],
  ])("%sとき、result を %s にして継続する", async (_name, action, url, result) => {
    // Arrange
    const session: Session = { runId, step: { kind: "showing", action, url: "https://shop.example/mypage" } };
    const { controller, api } = setUp({ session, page: { url } });

    // Act
    await controller.resume();

    // Assert
    expect(api.calls[0]).toMatchObject({ endpoint: "continue", body: { result } });
  });

  it("request の操作を表示している間にページが遷移したとき、要素のインデックスを除いて再表示する", async () => {
    // Arrange
    const request: Action = { type: "request", target: 5, message: "選んでください" };
    const session: Session = { runId, step: { kind: "showing", action: request, url: "https://shop.example/mypage" } };
    const { controller, api } = setUp({ session, page: { url: "https://shop.example/next" } });

    // Act
    await controller.resume();

    // Assert
    expect(api.calls).toHaveLength(0);
    expect(controller.getState()).toEqual({
      phase: "showing",
      action: { type: "request", message: "選んでください" },
      timeline: [],
    });
  });

  it("操作の後にページが遷移したとき、保存した結果で継続する", async () => {
    // Arrange
    const session: Session = { runId, step: { kind: "settling", result: "done" } };
    const { controller, api } = setUp({ session });

    // Act
    await controller.resume();

    // Assert
    expect(api.calls[0]).toMatchObject({ endpoint: "continue", key: "key-1", body: { result: "done" } });
  });

  it("目的を保存した Run から継続したとき、目的を状態に復元する", async () => {
    // Arrange
    const session: Session = { runId, goal: "送付先を変えたい", step: { kind: "ended", action: finishAction } };
    const { controller } = setUp({ session });

    // Act
    await controller.resume();

    // Assert
    expect(controller.getState()).toEqual({
      phase: "ended",
      action: finishAction,
      goal: "送付先を変えたい",
      timeline: [],
    });
  });

  it("保存した Run がないとき、resume しても idle のままにする", async () => {
    // Arrange
    const { controller, api } = setUp();

    // Act
    await controller.resume();

    // Assert
    expect(controller.getState()).toEqual({ phase: "idle" });
    expect(api.calls).toHaveLength(0);
  });

  it.each<[string, (controller: ReturnType<typeof setUp>["controller"]) => Promise<void>, ExecutionResult, Timeline]>([
    [
      "スキップした",
      (c) => c.skip(),
      "done",
      [
        { kind: "action", action: clickAction, status: "skipped" },
        { kind: "action", action: finishAction, status: "done" },
      ],
    ],
    [
      "代行が失敗した",
      (c) => c.delegate(),
      "failed",
      [
        { kind: "action", action: clickAction, status: "failed" },
        { kind: "action", action: finishAction, status: "done" },
      ],
    ],
    [
      "利用者が完了を報告した",
      (c) => c.proceed(),
      "done",
      [
        { kind: "action", action: clickAction, status: "done" },
        { kind: "action", action: finishAction, status: "done" },
      ],
    ],
  ])("%sとき、タイムラインの操作をその結果にして、次の操作を追加する", async (_name, act, executorResult, want) => {
    // Arrange
    const { controller, store } = setUp({ outcomes: [ok(clickAction), ok(finishAction)], executorResult });
    await controller.start("架空の目的");

    // Act
    await act(controller);

    // Assert
    expect(controller.getState()).toMatchObject({ phase: "ended", timeline: want });
    expect(store.box.session?.timeline).toEqual(want);
  });

  it("ask に回答したとき、タイムラインに回答の文を追加する", async () => {
    // Arrange
    const { controller } = setUp({ outcomes: [ok(askAction), ok(finishAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.answer({ option: 1 });

    // Assert
    expect(controller.getState()).toMatchObject({
      timeline: [
        { kind: "action", action: askAction, status: "done" },
        { kind: "answer", text: "B" },
        { kind: "action", action: finishAction, status: "done" },
      ],
    });
  });

  it("代行中にページが遷移したとき、遷移先のページでタイムラインの操作を保存した結果にする", async () => {
    // Arrange
    const timeline: Timeline = [{ kind: "action", action: clickAction, status: "current" }];
    const session: Session = { runId, timeline, step: { kind: "settling", result: "done" } };
    const { controller } = setUp({ session });

    // Act
    await controller.resume();

    // Assert
    expect(controller.getState()).toMatchObject({
      timeline: [
        { kind: "action", action: clickAction, status: "done" },
        { kind: "action", action: finishAction, status: "done" },
      ],
    });
  });

  it("reset したとき、保存した Run を削除して idle になる", async () => {
    // Arrange
    const { controller, store } = setUp({ outcomes: [ok(clickAction)] });
    await controller.start("架空の目的");

    // Act
    await controller.reset();

    // Assert
    expect(controller.getState()).toEqual({ phase: "idle" });
    expect(store.box.session).toBeUndefined();
  });
});
