import { describe, expect, it } from "vitest";
import type { Action, Operation } from "#/model/action.ts";
import type { ActionExecutor } from "#/model/action-executor.ts";
import type { AnnaiError, Outcome } from "#/model/annai-error.ts";
import type { PageReader } from "#/model/page-reader.ts";
import type { PageWatcher } from "#/model/page-watcher.ts";
import type { ContinueRunBody, RunApi, RunResponse, StartRunBody } from "#/model/run-api.ts";
import { createRunController, cursorMoveMs } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { type RawPage, toSendablePage } from "#/model/sendable-page.ts";
import type { Session, SessionStep, SessionStore } from "#/model/session-store.ts";
import type { Timeline } from "#/model/timeline.ts";

const runId = "3f1c9a2e-8b4d-4c6e-9a1f-2b3c4d5e6f70";
const goal = "請求書の送付先を変えたい";
const clickAction: Action = {
  type: "operate",
  operation: { kind: "click", target: 3 },
  label: "契約情報",
  message: "契約情報を押します",
};
const backAction: Action = {
  type: "operate",
  operation: { kind: "back" },
  label: "戻る",
  message: "前のページに戻ります",
};
const forwardAction: Action = {
  type: "operate",
  operation: { kind: "forward" },
  label: "進む",
  message: "次のページに進みます",
};
const requestAction: Action = { type: "request", targets: [5, 6], label: "送付先", message: "送付先を選んでください" };
const askAction: Action = { type: "ask", message: "どちらの住所？", options: [{ label: "自宅" }, { label: "勤務先" }] };
const finishAction: Action = { type: "finish", message: "送付先を変えました", outcome: "achieved" };
const rawPage: RawPage = { url: "https://shop.example/mypage?x=1", title: "会員トップ", format: "test/1", content: "" };
const sentPage = toSendablePage(rawPage);

// Deferred は、テストが解決する時点を決める Promise を表す。
type Deferred<T> = Readonly<{ promise: Promise<T>; resolve: (value: T) => void }>;

// deferred は、resolve を呼ぶまで解決しない Deferred を返す。
function deferred<T>(): Deferred<T> {
  let resolve: (value: T) => void = () => {};
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

// Call は、フェイクの API が受け取った呼び出しを表す。
type Call =
  | Readonly<{ endpoint: "start"; key: string; body: StartRunBody }>
  | Readonly<{ endpoint: "continue"; key: string; runId: string; body: ContinueRunBody }>;

// fakeApi は、outcomes を順に返し、呼び出しを calls に記録する RunApi を返す。
// outcomes を使い切った後は、finish を返す。
function fakeApi(outcomes: (Outcome<RunResponse> | Promise<Outcome<RunResponse>>)[]) {
  const calls: Call[] = [];
  const next = (): Promise<Outcome<RunResponse>> => Promise.resolve(outcomes.shift() ?? ok(finishAction, 99));
  const api: RunApi = {
    startRun: (body, key) => {
      calls.push({ endpoint: "start", key, body });
      return next();
    },
    continueRun: (id, body, key) => {
      calls.push({ endpoint: "continue", key, runId: id, body });
      return next();
    },
  };
  return { api, calls };
}

// ok は、ステップ step で action を返した成功の Outcome を返す。previousDone があれば previous_done に含める。
function ok(action: Action, step: number, previousDone?: boolean): Outcome<RunResponse> {
  return {
    ok: true,
    value: { run_id: runId, step, action, ...(previousDone === undefined ? {} : { previous_done: previousDone }) },
  };
}

// failure は、error で失敗した Outcome を返す。
function failure(error: AnnaiError): Outcome<RunResponse> {
  return { ok: false, error };
}

// fakeReader は、page を返す PageReader を返す。
function fakeReader(page: RawPage): PageReader {
  return { read: async () => page };
}

// fakeExecutor は、execute で succeeded を返す ActionExecutor を返す。
// 呼び出しは、log に順に記録する。
function fakeExecutor(log: string[], succeeded: boolean | Promise<boolean>) {
  const executed: Operation[] = [];
  const executor: ActionExecutor = {
    reveal: async (targets) => {
      log.push(`reveal:${targets.join(",")}`);
    },
    execute: async (operation) => {
      log.push(`execute:${operation.kind}`);
      executed.push(operation);
      return succeeded;
    },
  };
  return { executor, executed };
}

// Watch は、フェイクの PageWatcher が受け取った監視の登録を表す。
type Watch = Readonly<{ targets: readonly number[]; onChanged: () => void }>;

// fakeWatcher は、監視の登録を watches に記録し、解除した回数を数える PageWatcher を返す。
// テストは、記録した onChanged を呼んでページの変化を再現する。
function fakeWatcher() {
  const watches: Watch[] = [];
  const counter = { unwatched: 0 };
  const watcher: PageWatcher = {
    watch: (targets, onChanged) => {
      watches.push({ targets, onChanged });
      return () => {
        counter.unwatched += 1;
      };
    },
  };
  return { watcher, watches, counter };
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
// heldWait と同じ時間の待機は、held を解決するまで終わらない。それ以外の待機はすぐに終わる。
function setUp(
  options: {
    outcomes?: (Outcome<RunResponse> | Promise<Outcome<RunResponse>>)[];
    page?: Partial<RawPage>;
    succeeded?: boolean | Promise<boolean>;
    irreversible?: (operation: Operation) => boolean;
    session?: Session;
    heldWait?: number;
  } = {},
) {
  const log: string[] = [];
  const api = fakeApi(options.outcomes ?? []);
  const executor = fakeExecutor(log, options.succeeded ?? true);
  const watcher = fakeWatcher();
  const store = fakeStore(options.session);
  const held = deferred<void>();
  let id = 0;
  const controller = createRunController({
    pageReader: fakeReader({ ...rawPage, ...options.page }),
    runApi: api.api,
    executor: executor.executor,
    guard: { mayBeIrreversible: options.irreversible ?? (() => false) },
    watcher: watcher.watcher,
    sessionStore: store.store,
    newId: () => `key-${++id}`,
    wait: (ms) => {
      log.push(`wait:${ms}`);
      return ms === options.heldWait ? held.promise : Promise.resolve();
    },
  });
  const states: RunState[] = [];
  controller.subscribe(() => states.push(controller.getState()));
  return { controller, api, executor, watcher, store, log, held, states };
}

// flush は、待機中の非同期の処理を進める。
async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
}

describe("createRunController", () => {
  describe("sendGoal", () => {
    it("Run がないとき、新しいキーで目的と、クエリを除いた画面を start で送信する", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(requestAction, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(api.calls).toEqual([{ endpoint: "start", key: "key-1", body: { goal, page: sentPage } }]);
      expect(controller.getState()).toMatchObject({
        phase: "showing",
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: requestAction, status: "current" },
        ],
      });
    });

    it("request を表示している間に sendGoal したとき、送信しない", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.sendGoal("別の目的");

      // Assert
      expect(api.calls).toHaveLength(1);
      expect(controller.getState().phase).toBe("showing");
    });
  });

  describe("operate", () => {
    it("click が返ったとき、要素までスクロールし、カーソルの移動を待機してから実行し、成功を返ったステップの番号で送信する", async () => {
      // Arrange
      const { controller, api, executor, log, states } = setUp({ outcomes: [ok(clickAction, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(log.slice(0, 3)).toEqual(["reveal:3", `wait:${cursorMoveMs}`, "execute:click"]);
      expect(states).toContainEqual(expect.objectContaining({ phase: "operating", cursor: { target: 3, seq: 1 } }));
      expect(executor.executed).toEqual([{ kind: "click", target: 3 }]);
      expect(api.calls[1]).toEqual({
        endpoint: "continue",
        key: "key-2",
        runId,
        body: { base_step: 1, event: { type: "operated", succeeded: true }, page: sentPage },
      });
    });

    it("実行に成功したとき、タイムラインの操作を done にする", async () => {
      // Arrange
      const { controller } = setUp({ outcomes: [ok(clickAction, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "done" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("実行に失敗したとき、タイムラインの操作を failed にし、画面の変化を待機せずに succeeded を false で送信する", async () => {
      // Arrange
      const { controller, api, log } = setUp({ outcomes: [ok(clickAction, 1)], succeeded: false });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "operated", succeeded: false } });
      expect(log.slice(log.indexOf("execute:click") + 1)).toEqual([]);
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "failed" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it.each<[string, Action]>([
      ["back", backAction],
      ["forward", forwardAction],
    ])("%s が返ったとき、スクロールもカーソルの移動もせずに実行する", async (kind, action) => {
      // Arrange
      const { controller, log, states } = setUp({ outcomes: [ok(action, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(log[0]).toBe(`execute:${kind}`);
      expect(log).not.toContain(`wait:${cursorMoveMs}`);
      expect(states.some((state) => "cursor" in state)).toBe(false);
    });

    it("元に戻せないおそれがある操作が返ったとき、実行せずに確認として表示し、カーソルを要素まで移動させて監視する", async () => {
      // Arrange
      const { controller, executor, log, watcher } = setUp({
        outcomes: [ok(clickAction, 1)],
        irreversible: () => true,
      });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(controller.getState()).toEqual({
        phase: "showing",
        action: clickAction,
        confirm: true,
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "current", confirm: true },
        ],
        cursor: { target: 3, seq: 1 },
      });
      expect(executor.executed).toEqual([]);
      expect(log).toEqual(["reveal:3", `wait:${cursorMoveMs}`]);
      expect(watcher.watches.map((watch) => watch.targets)).toEqual([[3]]);
    });

    it("confirm が true の操作が返ったとき、元に戻せないおそれがないと判定されても、実行せずに確認として表示し、カーソルを要素まで移動させる", async () => {
      // Arrange
      const confirmAction: Action = { ...clickAction, confirm: true };
      const { controller, executor, log } = setUp({ outcomes: [ok(confirmAction, 1)], irreversible: () => false });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(controller.getState()).toEqual({
        phase: "showing",
        action: confirmAction,
        confirm: true,
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: confirmAction, status: "current", confirm: true },
        ],
        cursor: { target: 3, seq: 1 },
      });
      expect(executor.executed).toEqual([]);
      expect(log).toEqual(["reveal:3", `wait:${cursorMoveMs}`]);
    });

    it("確認として表示した操作を approve したとき、実行して succeeded を true で送信し、操作を done にする", async () => {
      // Arrange
      const { controller, api, executor, watcher } = setUp({
        outcomes: [ok(clickAction, 1)],
        irreversible: () => true,
      });
      await controller.sendGoal(goal);

      // Act
      await controller.approve();

      // Assert
      expect(executor.executed).toEqual([clickAction.operation]);
      expect(watcher.counter.unwatched).toBe(1);
      expect(api.calls[1]?.body).toMatchObject({ base_step: 1, event: { type: "operated", succeeded: true } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "done", confirm: true },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("確認として表示した操作を approve して実行に失敗したとき、succeeded を false で送信し、操作を failed にする", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(clickAction, 1)], irreversible: () => true, succeeded: false });
      await controller.sendGoal(goal);

      // Act
      await controller.approve();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "operated", succeeded: false } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "failed", confirm: true },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("確認として表示した操作に complete したとき、何も送信しない", async () => {
      // Arrange
      const { controller, api, executor } = setUp({ outcomes: [ok(clickAction, 1)], irreversible: () => true });
      await controller.sendGoal(goal);

      // Act
      await controller.complete();

      // Assert
      expect(executor.executed).toEqual([]);
      expect(api.calls).toHaveLength(1);
    });

    it("確認として表示した操作に skip したとき、何も送信しない", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(clickAction, 1)], irreversible: () => true });
      await controller.sendGoal(goal);

      // Act
      await controller.skip();

      // Assert
      expect(api.calls).toHaveLength(1);
    });

    it("request を表示しているときに deny したとき、何も送信しない", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.deny();

      // Assert
      expect(api.calls).toHaveLength(1);
    });

    it("request を表示しているときに approve したとき、何も実行せず、何も送信しない", async () => {
      // Arrange
      const { controller, api, executor } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.approve();

      // Assert
      expect(executor.executed).toEqual([]);
      expect(api.calls).toHaveLength(1);
    });

    it("確認として表示した操作を deny したとき、cancelled を送信し、操作を skipped にする", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(clickAction, 1)], irreversible: () => true });
      await controller.sendGoal(goal);

      // Act
      await controller.deny();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "cancelled" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "skipped", confirm: true },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("カーソルの移動を待機している間に cancel したとき、実行せずに cancelled を送信し、操作を skipped にする", async () => {
      // Arrange
      const { controller, api, executor, held } = setUp({ outcomes: [ok(clickAction, 1)], heldWait: cursorMoveMs });
      const running = controller.sendGoal(goal);
      await flush();

      // Act
      await controller.cancel();
      held.resolve();
      await running;

      // Assert
      expect(executor.executed).toEqual([]);
      expect(api.calls).toHaveLength(2);
      expect(api.calls[1]?.body).toMatchObject({ base_step: 1, event: { type: "cancelled" } });
      expect(controller.getState()).toMatchObject({
        phase: "finished",
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "skipped" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });
  });

  describe("request", () => {
    it("request が返ったとき、確認ではない表示にし、すべての対象の要素までスクロールして監視する", async () => {
      // Arrange
      const { controller, log, watcher } = setUp({ outcomes: [ok(requestAction, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(controller.getState()).toMatchObject({ phase: "showing", action: requestAction, confirm: false });
      expect(log).toEqual(["reveal:5,6"]);
      expect(watcher.watches.map((watch) => watch.targets)).toEqual([[5, 6]]);
    });

    it("complete したとき、監視を解除して completed を送信し、依頼を done にする", async () => {
      // Arrange
      const { controller, api, watcher } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.complete();

      // Assert
      expect(watcher.counter.unwatched).toBe(1);
      expect(api.calls[1]?.body).toMatchObject({ base_step: 1, event: { type: "completed" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: requestAction, status: "done" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("skip したとき、skipped を送信し、依頼を skipped にする", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.skip();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "skipped" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: requestAction, status: "skipped" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("ページの変化を検知したとき、changed を送信し、依頼を waiting にする", async () => {
      // Arrange
      const { controller, api, watcher } = setUp({ outcomes: [ok(requestAction, 1), ok(askAction, 2)] });
      await controller.sendGoal(goal);

      // Act
      watcher.watches[0]?.onChanged();
      await flush();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ base_step: 1, event: { type: "changed" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: requestAction, status: "waiting" },
          { kind: "action", action: askAction, status: "current" },
        ],
      });
    });

    it("waiting の依頼の後に previous_done が true の応答が返ったとき、依頼を done にする", async () => {
      // Arrange
      const { controller, watcher } = setUp({ outcomes: [ok(requestAction, 1), ok(askAction, 2, true)] });
      await controller.sendGoal(goal);

      // Act
      watcher.watches[0]?.onChanged();
      await flush();

      // Assert
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: requestAction, status: "done" },
          { kind: "action", action: askAction, status: "current" },
        ],
      });
    });
  });

  describe("ask", () => {
    it("選択肢で answer したとき、answered と回答を送信し、選択肢の文言をタイムラインに追加する", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(askAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.answer({ option: 1 });

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ base_step: 1, event: { type: "answered", answer: { option: 1 } } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: askAction, status: "done" },
          { kind: "answer", text: "勤務先" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("skip したとき、skipped を送信し、質問を skipped にする", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(askAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.skip();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "skipped" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: askAction, status: "skipped" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("ページの変化を検知したとき、changed を送信し、質問を skipped にする", async () => {
      // Arrange
      const { controller, api, watcher } = setUp({ outcomes: [ok(askAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      watcher.watches[0]?.onChanged();
      await flush();

      // Assert
      expect(api.calls[1]?.body).toMatchObject({ event: { type: "changed" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: askAction, status: "skipped" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it("質問を表示している間に complete したとき、送信しない", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(askAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.complete();

      // Assert
      expect(api.calls).toHaveLength(1);
    });
  });

  describe("finish", () => {
    it("finish が返ったとき、finished にしてカーソルを消す", async () => {
      // Arrange
      const { controller, store } = setUp({ outcomes: [ok(clickAction, 1), ok(finishAction, 2)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(controller.getState()).toEqual({
        phase: "finished",
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "done" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
      expect(store.box.session).toMatchObject({ runId, shownStep: 2, step: { kind: "finished" } });
    });

    it("finished で sendGoal したとき、同じ Run を goal と finish のステップの番号で継続する", async () => {
      // Arrange
      const { controller, api } = setUp({ outcomes: [ok(finishAction, 2)] });
      await controller.sendGoal(goal);

      // Act
      await controller.sendGoal("別の目的");

      // Assert
      expect(api.calls[1]).toEqual({
        endpoint: "continue",
        key: "key-2",
        runId,
        body: { base_step: 2, event: { type: "goal", goal: "別の目的" }, page: sentPage },
      });
    });
  });

  describe("stop", () => {
    it("annai が操作を実行している間に stop したとき、実行が終わった後も stopped のままにし、出来事を送信しない", async () => {
      // Arrange
      const executing = deferred<boolean>();
      const { controller, api, store } = setUp({ outcomes: [ok(clickAction, 1)], succeeded: executing.promise });
      const running = controller.sendGoal(goal);
      await flush();

      // Act
      await controller.stop();
      executing.resolve(true);
      await running;

      // Assert
      expect(controller.getState().phase).toBe("stopped");
      expect(store.box.session?.step).toEqual({ kind: "stopped" });
      expect(api.calls).toHaveLength(1);
    });

    it("応答を待っている間に stop したとき、stopped にし、後から返った応答を表示しない", async () => {
      // Arrange
      const late = deferred<Outcome<RunResponse>>();
      const { controller, store } = setUp({ outcomes: [ok(requestAction, 1), late.promise] });
      await controller.sendGoal(goal);
      const running = controller.complete();
      await flush();

      // Act
      await controller.stop();
      late.resolve(ok(askAction, 2));
      await running;

      // Assert
      const timeline: Timeline = [
        { kind: "goal", text: goal },
        { kind: "action", action: requestAction, status: "done" },
        { kind: "stopped" },
      ];
      expect(controller.getState()).toEqual({ phase: "stopped", timeline });
      expect(store.box.session).toEqual({ runId, shownStep: 1, timeline, step: { kind: "stopped" } });
    });

    it("stop した後に sendGoal したとき、同じ Run を goal と最後に表示したステップの番号で継続する", async () => {
      // Arrange
      const late = deferred<Outcome<RunResponse>>();
      const { controller, api } = setUp({ outcomes: [ok(requestAction, 1), late.promise] });
      await controller.sendGoal(goal);
      const running = controller.complete();
      await flush();
      await controller.stop();
      late.resolve(ok(askAction, 2));
      await running;

      // Act
      await controller.sendGoal("別の目的");

      // Assert
      expect(api.calls[2]).toMatchObject({
        endpoint: "continue",
        runId,
        body: { base_step: 1, event: { type: "goal", goal: "別の目的" } },
      });
    });

    it("最初の応答が返る前に stop した後に sendGoal したとき、新しい Run を start で開始する", async () => {
      // Arrange
      const late = deferred<Outcome<RunResponse>>();
      const { controller, api } = setUp({ outcomes: [late.promise] });
      const running = controller.sendGoal(goal);
      await flush();
      await controller.stop();
      late.resolve(ok(requestAction, 1));
      await running;

      // Act
      await controller.sendGoal("別の目的");

      // Assert
      expect(api.calls[1]).toEqual({
        endpoint: "start",
        key: "key-2",
        body: { goal: "別の目的", page: sentPage },
      });
    });
  });

  describe("reset", () => {
    it("reset したとき、保存した Run を削除して idle になる", async () => {
      // Arrange
      const { controller, store } = setUp({ outcomes: [ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.reset();

      // Assert
      expect(controller.getState()).toEqual({ phase: "idle" });
      expect(store.box.session).toBeUndefined();
    });
  });

  describe("失敗", () => {
    it.each<[AnnaiError, number]>([
      [{ kind: "conflict" }, 1000],
      [{ kind: "retryable" }, 1000],
      [{ kind: "network" }, 1000],
      [{ kind: "busy", retryAfterSeconds: 7 }, 7000],
    ])("%o で失敗した後に成功したとき、待機してから同じキーで再送する", async (error, firstWait) => {
      // Arrange
      const { controller, api, log } = setUp({ outcomes: [failure(error), failure(error), ok(requestAction, 1)] });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(api.calls.map((call) => call.key)).toEqual(["key-1", "key-1", "key-1"]);
      expect(log[0]).toBe(`wait:${firstWait}`);
      expect(controller.getState().phase).toBe("showing");
    });

    it("再送しても失敗し続けたとき、3回再送した後に再送できる failed になる", async () => {
      // Arrange
      const errors = Array.from({ length: 5 }, () => failure({ kind: "network" }));
      const { controller, api } = setUp({ outcomes: errors });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(api.calls).toHaveLength(4);
      expect(controller.getState()).toEqual({
        phase: "failed",
        problem: "network",
        canRetry: true,
        timeline: [{ kind: "goal", text: goal }],
      });
    });

    it("再送できる failed で retry したとき、同じキーで送信する", async () => {
      // Arrange
      const errors = Array.from({ length: 4 }, () => failure({ kind: "network" }));
      const { controller, api } = setUp({ outcomes: [...errors, ok(requestAction, 1)] });
      await controller.sendGoal(goal);

      // Act
      await controller.retry();

      // Assert
      expect(api.calls.at(-1)?.key).toBe("key-1");
      expect(controller.getState().phase).toBe("showing");
    });

    it.each<AnnaiError>([{ kind: "too-large" }, { kind: "not-found" }, { kind: "limit" }, { kind: "unavailable" }])(
      "%o で失敗したとき、再送せずに保存した Run を削除し、タイムラインは残す",
      async (error) => {
        // Arrange
        const { controller, api, store } = setUp({ outcomes: [failure(error)] });

        // Act
        await controller.sendGoal(goal);

        // Assert
        expect(api.calls).toHaveLength(1);
        expect(controller.getState()).toEqual({
          phase: "failed",
          problem: error.kind,
          canRetry: false,
          timeline: [{ kind: "goal", text: goal }],
        });
        expect(store.box.session).toBeUndefined();
      },
    );

    it("画面にパスワード欄が残っているとき、送信せずに再送できない unexpected の failed になる", async () => {
      // Arrange
      const { controller, api } = setUp({ page: { content: "[0]<input type=password />" } });

      // Act
      await controller.sendGoal(goal);

      // Assert
      expect(api.calls).toHaveLength(0);
      expect(controller.getState()).toMatchObject({ phase: "failed", problem: "unexpected", canRetry: false });
    });
  });

  describe("resume", () => {
    const savedTimeline = (action: Action, confirm?: true): Timeline => [
      { kind: "goal", text: goal },
      { kind: "action", action, status: "current", ...(confirm === undefined ? {} : { confirm }) },
    ];

    // saved は、ステップ 4 まで表示した Run を、段階 step で保存した Session を返す。
    const saved = (step: SessionStep, timeline: Timeline = [{ kind: "goal", text: goal }]): Session => ({
      runId,
      shownStep: 4,
      timeline,
      step,
    });

    it("送信中に保存した Run を同じ URL のページで resume したとき、同じキーと本文で再送する", async () => {
      // Arrange
      const body: ContinueRunBody = { base_step: 4, event: { type: "completed" }, page: sentPage };
      const session = saved({ kind: "sending", request: { endpoint: "continue", key: "key-9", runId, body } });
      const { controller, api } = setUp({ session });

      // Act
      await controller.resume();

      // Assert
      expect(api.calls).toEqual([{ endpoint: "continue", key: "key-9", runId, body }]);
    });

    it("送信した後に別の URL のページに遷移して resume したとき、同じ出来事を新しい画面と新しいキーで送信する", async () => {
      // Arrange
      const body: ContinueRunBody = { base_step: 4, event: { type: "completed" }, page: sentPage };
      const session = saved({ kind: "sending", request: { endpoint: "continue", key: "key-9", runId, body } });
      const { controller, api } = setUp({ session, page: { url: "https://shop.example/contract", title: "契約情報" } });

      // Act
      await controller.resume();

      // Assert
      const page = toSendablePage({ ...rawPage, url: "https://shop.example/contract", title: "契約情報" });
      expect(api.calls).toEqual([{ endpoint: "continue", key: "key-1", runId, body: { ...body, page } }]);
    });

    it("Run の開始を送信した後に別の URL のページに遷移して resume したとき、同じ目的を新しい画面と新しいキーで送信する", async () => {
      // Arrange
      const session: Session = {
        timeline: [{ kind: "goal", text: goal }],
        step: { kind: "sending", request: { endpoint: "start", key: "key-9", body: { goal, page: sentPage } } },
      };
      const { controller, api } = setUp({ session, page: { url: "https://shop.example/contract" } });

      // Act
      await controller.resume();

      // Assert
      const page = toSendablePage({ ...rawPage, url: "https://shop.example/contract" });
      expect(api.calls).toEqual([{ endpoint: "start", key: "key-1", body: { goal, page } }]);
    });

    it("出来事を決めた後に保存した Run を resume したとき、保存した出来事を新しいキーで送信する", async () => {
      // Arrange
      const session = saved({ kind: "settling", event: { type: "operated", succeeded: true } });
      const { controller, api } = setUp({ session });

      // Act
      await controller.resume();

      // Assert
      expect(api.calls).toEqual([
        {
          endpoint: "continue",
          key: "key-1",
          runId,
          body: { base_step: 4, event: { type: "operated", succeeded: true }, page: sentPage },
        },
      ]);
    });

    it("operate を実行する前に保存した Run を resume したとき、実行せずに changed を送信し、操作を skipped にする", async () => {
      // Arrange
      const session = saved({ kind: "operating", action: clickAction }, savedTimeline(clickAction));
      const { controller, api, executor } = setUp({ session });

      // Act
      await controller.resume();

      // Assert
      expect(executor.executed).toEqual([]);
      expect(api.calls[0]?.body).toMatchObject({ base_step: 4, event: { type: "changed" } });
      expect(controller.getState()).toMatchObject({
        timeline: [
          { kind: "goal", text: goal },
          { kind: "action", action: clickAction, status: "skipped" },
          { kind: "action", action: finishAction, status: "done" },
        ],
      });
    });

    it.each<[string, SessionStep, Timeline, string]>([
      ["request", { kind: "showing", action: requestAction }, savedTimeline(requestAction), "waiting"],
      ["ask", { kind: "showing", action: askAction }, savedTimeline(askAction), "skipped"],
      [
        "確認のための operate",
        { kind: "showing", action: clickAction, confirm: true },
        savedTimeline(clickAction, true),
        "waiting",
      ],
    ])(
      "%s の表示中に保存した Run を resume したとき、changed を送信し、操作を %s にする",
      async (_name, step, timeline, status) => {
        // Arrange
        const { controller, api } = setUp({ session: saved(step, timeline) });

        // Act
        await controller.resume();

        // Assert
        expect(api.calls[0]?.body).toMatchObject({ base_step: 4, event: { type: "changed" } });
        expect(controller.getState()).toMatchObject({
          timeline: [{ kind: "goal" }, { kind: "action", status }, { kind: "action", action: finishAction }],
        });
      },
    );

    it.each<[string, SessionStep]>([
      ["finished", { kind: "finished" }],
      ["stopped", { kind: "stopped" }],
    ])("%s で保存した Run を resume したとき、送信せずにその段階とタイムラインを復元する", async (phase, step) => {
      // Arrange
      const { controller, api } = setUp({ session: saved(step) });

      // Act
      await controller.resume();

      // Assert
      expect(api.calls).toHaveLength(0);
      expect(controller.getState()).toEqual({ phase, timeline: [{ kind: "goal", text: goal }] });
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
  });
});
