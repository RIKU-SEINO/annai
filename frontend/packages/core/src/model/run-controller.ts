import { type Action, type Answer, type RunEvent, targetsOf } from "#/model/action.ts";
import type { ActionExecutor } from "#/model/action-executor.ts";
import type { AnnaiError, Outcome } from "#/model/annai-error.ts";
import type { IrreversibleGuard } from "#/model/irreversible-guard.ts";
import type { PageReader } from "#/model/page-reader.ts";
import type { PageWatcher } from "#/model/page-watcher.ts";
import type { RunApi, RunResponse } from "#/model/run-api.ts";
import type { Cursor, Problem, RunState } from "#/model/run-state.ts";
import { type SendablePage, toSendablePage } from "#/model/sendable-page.ts";
import type { PendingRequest, Session, SessionStep, SessionStore } from "#/model/session-store.ts";
import {
  answerText,
  appendAction,
  appendEntry,
  type CardStatus,
  markPreviousDone,
  settleCurrent,
  type Timeline,
} from "#/model/timeline.ts";

// maxRetries は、再送する回数の上限を表す。
const maxRetries = 3;

// retryIntervalMs は、再送するまでに待機する時間の単位を表す。再送の回数に比例して長くする。
const retryIntervalMs = 1000;

// settleMs は、操作の後に画面の変化を待機する時間を表す。
const settleMs = 800;

// cursorMoveMs は、annai のカーソルが要素まで移動するのを待機する時間を表す。
// ui のカーソルの移動のアニメーションの時間と一致させる。
export const cursorMoveMs = 600;

// PhaseState は、タイムラインと annai のカーソルを付加する前の Run の状態を表す。
type PhaseState = RunState extends infer S ? (S extends unknown ? Omit<S, "timeline" | "cursor"> : never) : never;

// RunController は、Run を進める処理を表す。
export interface RunController {
  // getState は、Run の状態を返す。
  getState(): RunState;
  // subscribe は、状態が変わるたびに listener を呼ぶように登録し、登録を解除する関数を返す。
  subscribe(listener: () => void): () => void;
  // resume は、保存した Run があれば、ページの遷移後に続きから進める。
  resume(): Promise<void>;
  // sendGoal は、目的 goal を送信する。Run がなければ開始し、あればそれまでの履歴を引き継いで続ける。
  sendGoal(goal: string): Promise<void>;
  // complete は、表示中の依頼を利用者が完了したことを API に送信する。
  complete(): Promise<void>;
  // skip は、表示中の依頼か質問を利用者がスキップしたことを API に送信する。
  skip(): Promise<void>;
  // answer は、質問への回答 answer を API に送信する。
  answer(answer: Answer): Promise<void>;
  // approve は、実行する前に確認している operate を、利用者が承認したため実行し、その結果を API に送信する。
  approve(): Promise<void>;
  // deny は、実行する前に確認している operate を、利用者が拒否したことを API に送信する。
  deny(): Promise<void>;
  // cancel は、annai がまだ実行していない operate を中止し、そのことを API に送信する。
  cancel(): Promise<void>;
  // stop は、応答を待っている間に、決めている途中の操作を破棄し、次の目的を受け付ける状態にする。
  stop(): Promise<void>;
  // retry は、失敗したリクエストを同じキーで再送する。
  retry(): Promise<void>;
  // reset は、Run を破棄し、目的を入力する前の状態に戻す。
  reset(): Promise<void>;
}

// RunControllerDeps は、RunController が使う依存を表す。
export type RunControllerDeps = Readonly<{
  pageReader: PageReader;
  runApi: RunApi;
  executor: ActionExecutor;
  guard: IrreversibleGuard;
  watcher: PageWatcher;
  sessionStore: SessionStore;
  // newId は、Idempotency-Key に使う ID を生成する。
  newId: () => string;
  // wait は、ms の間待機する Promise を返す。
  wait: (ms: number) => Promise<void>;
}>;

// retryableKinds は、同じキーで再送する失敗の種類を表す。
const retryableKinds: ReadonlySet<AnnaiError["kind"]> = new Set(["conflict", "retryable", "network", "busy"]);

// createRunController は、deps を使って Run を進める RunController を生成する。
export function createRunController(deps: RunControllerDeps): RunController {
  let state: RunState = { phase: "idle" };
  let runId: string | undefined;
  let shownStep: number | undefined;
  let step: SessionStep | undefined;
  let timeline: Timeline = [];
  let cursor: Cursor | undefined;
  let cursorSeq = 0;
  // generation は、停止、中止、リセットのたびに増やし、それより前に始めた処理の結果を破棄するために使う。
  let generation = 0;
  let stopWatching: (() => void) | undefined;
  const listeners = new Set<() => void>();

  // setState は、状態を、next にタイムラインと annai のカーソルを付加した値にし、登録した listener に通知する。
  const setState = (next: PhaseState): void => {
    state = next.phase === "idle" ? next : { ...next, timeline, ...(cursor === undefined ? {} : { cursor }) };
    for (const listener of listeners) listener();
  };

  // persist は、next を、Run の ID と最後に表示したステップの番号とタイムラインを付加して保存する。
  const persist = async (next: SessionStep): Promise<void> => {
    step = next;
    const session: Session = {
      ...(runId === undefined ? {} : { runId }),
      ...(shownStep === undefined ? {} : { shownStep }),
      timeline,
      step: next,
    };
    await deps.sessionStore.save(session);
  };

  // clear は、保存した Run を削除し、メモリの Run も破棄する。
  const clear = async (): Promise<void> => {
    runId = undefined;
    shownStep = undefined;
    step = undefined;
    timeline = [];
    cursor = undefined;
    await deps.sessionStore.clear();
  };

  // unwatch は、ページの変化の監視を解除する。
  const unwatch = (): void => {
    stopWatching?.();
    stopWatching = undefined;
  };

  // interrupt は、実行中の処理の結果を破棄するため generation を増やし、ページの変化の監視を解除する。
  const interrupt = (): number => {
    unwatch();
    generation += 1;
    return generation;
  };

  // readPage は、画面を読み取り、送信してよいと検証した画面を返す。
  const readPage = async (): Promise<SendablePage> => toSendablePage(await deps.pageReader.read());

  // fail は、problem で停止した状態にする。再送できない場合は保存した Run を削除する。
  const fail = async (problem: Problem, canRetry: boolean): Promise<void> => {
    if (!canRetry) {
      const kept = timeline;
      await clear();
      timeline = kept;
    }
    setState({ phase: "failed", problem, canRetry });
  };

  // send は、request を保存してから送信し、レスポンスか失敗に応じて状態を変える。
  const send = async (request: PendingRequest, token: number): Promise<void> => {
    await persist({ kind: "sending", request });
    setState({ phase: "sending" });
    const outcome = await callWithRetry(deps, request);
    if (token !== generation) return;
    if (!outcome.ok) {
      await fail(outcome.error.kind, retryableKinds.has(outcome.error.kind));
      return;
    }
    await receive(outcome.value, token);
  };

  // continueWith は、event と画面 page で Run を継続する。page がなければ画面を読み取る。
  const continueWith = async (event: RunEvent, token: number, page?: SendablePage): Promise<void> => {
    if (runId === undefined || shownStep === undefined) throw new Error("no run to continue");
    const body = { base_step: shownStep, event, page: page ?? (await readPage()) };
    await send({ endpoint: "continue", key: deps.newId(), runId, body }, token);
  };

  // receive は、レスポンスの操作を、種類に応じて実行するか表示する。
  const receive = async (response: RunResponse, token: number): Promise<void> => {
    runId = response.run_id;
    shownStep = response.step;
    if (response.previous_done === true) timeline = markPreviousDone(timeline);
    const { action } = response;
    if (action.type === "finish") {
      timeline = appendAction(timeline, action, false);
      cursor = undefined;
      await persist({ kind: "finished" });
      setState({ phase: "finished" });
      return;
    }
    if (action.type === "operate" && action.operation !== undefined) {
      if (action.confirm === true || deps.guard.mayBeIrreversible(action.operation)) {
        await confirmOperate(action, token);
        return;
      }
      await operate(action, token);
      return;
    }
    await show(action);
  };

  // operate は、annai のカーソルを要素まで移動させてから action の操作を実行し、その結果を API に送信する。
  const operate = async (action: Action, token: number): Promise<void> => {
    timeline = appendAction(timeline, action, false);
    await persist({ kind: "operating", action });
    setState({ phase: "operating", action });
    if (!(await moveCursor(action, token, () => setState({ phase: "operating", action })))) return;
    await execute(action, token);
  };

  // moveCursor は、action の要素までスクロールし、annai のカーソルを移動させ、移動を待機した後も token が有効かを返す。
  // render は、カーソルを表示するために状態を通知する。
  const moveCursor = async (action: Action, token: number, render: () => void): Promise<boolean> => {
    const [target] = targetsOf(action);
    if (target === undefined) return true;
    await deps.executor.reveal([target]);
    if (token !== generation) return false;
    cursorSeq += 1;
    cursor = { target, seq: cursorSeq };
    render();
    await deps.wait(cursorMoveMs);
    return token === generation;
  };

  // execute は、action の操作を実行し、その結果を API に送信する。
  const execute = async (action: Action, token: number): Promise<void> => {
    const { operation } = action;
    if (operation === undefined) throw new Error("operate without operation");
    // 操作でページが遷移するとこのページの処理は停止するため、遷移先の resume が送信できるよう、実行する前に成功として保存する。
    await persist({ kind: "settling", event: { type: "operated", succeeded: true } });
    setState({ phase: "sending" });
    const succeeded = await deps.executor.execute(operation);
    if (token !== generation) return;
    timeline = settleCurrent(timeline, succeeded ? "done" : "failed");
    const event: RunEvent = { type: "operated", succeeded };
    await persist({ kind: "settling", event });
    if (succeeded) {
      await deps.wait(settleMs);
      if (token !== generation) return;
    }
    await continueWith(event, token);
  };

  // confirmOperate は、annai のカーソルを action の要素まで移動させ、実行する前に利用者の確認を待つ。
  const confirmOperate = async (action: Action, token: number): Promise<void> => {
    timeline = appendAction(timeline, action, true);
    await persist({ kind: "showing", action, confirm: true });
    setState({ phase: "showing", action, confirm: true });
    if (!(await moveCursor(action, token, () => setState({ phase: "showing", action, confirm: true })))) return;
    stopWatching = deps.watcher.watch(targetsOf(action), () => {
      void guarded(() => settleShowing({ type: "changed" }, "waiting", true));
    });
  };

  // show は、action を表示中の状態にして保存し、ページの変化を監視する。
  const show = async (action: Action): Promise<void> => {
    timeline = appendAction(timeline, action, false);
    await persist({ kind: "showing", action });
    setState({ phase: "showing", action, confirm: false });
    const targets = targetsOf(action);
    if (targets.length > 0) await deps.executor.reveal(targets);
    stopWatching = deps.watcher.watch(targets, () => {
      void guarded(() => settleShowing({ type: "changed" }, changedStatus(action, false), true));
    });
  };

  // settleShowing は、表示中の操作を status の状態にし、event を API に送信する。
  const settleShowing = async (event: RunEvent, status: Exclude<CardStatus, "current">, waitForPage: boolean) => {
    const token = interrupt();
    timeline = settleCurrent(timeline, status);
    await persist({ kind: "settling", event });
    setState({ phase: "sending" });
    if (waitForPage) {
      await deps.wait(settleMs);
      if (token !== generation) return;
    }
    await continueWith(event, token);
  };

  // guarded は、想定していないエラーを、パネルに表示できる状態に変換する。
  const guarded = async (task: () => Promise<void>): Promise<void> => {
    try {
      await task();
    } catch (error) {
      console.error("annai: unexpected error", error instanceof Error ? error.name : typeof error);
      setState({ phase: "failed", problem: "unexpected", canRetry: step?.kind === "sending" });
    }
  };

  // showing は、表示中の request か ask と、operate を実行せずに依頼しているかを返す。
  const showing = (): { action: Action; confirm: boolean } | undefined =>
    state.phase === "showing" ? { action: state.action, confirm: state.confirm } : undefined;

  // refreshed は、ページが遷移した後に再送する request を返す。
  // 送信した後にページが遷移した場合は、遷移する前の画面で判断させないため、新しい画面と新しいキーのリクエストにする。
  const refreshed = async (request: PendingRequest): Promise<PendingRequest> => {
    const page = await readPage();
    if (page.url === request.body.page.url) return request;
    const key = deps.newId();
    return request.endpoint === "start"
      ? { endpoint: "start", key, body: { goal: request.body.goal, page } }
      : { endpoint: "continue", key, runId: request.runId, body: { ...request.body, page } };
  };

  // resumeStep は、ページが遷移する前の段階 saved から、遷移先のページで Run を継続する。
  const resumeStep = async (saved: SessionStep): Promise<void> => {
    const token = interrupt();
    switch (saved.kind) {
      case "sending":
        await send(await refreshed(saved.request), token);
        return;
      case "settling":
        setState({ phase: "sending" });
        await continueWith(saved.event, token);
        return;
      case "operating":
        // annai が実行する前にページが遷移したため、操作を取りやめ、ページの変化として送信する。
        timeline = settleCurrent(timeline, "skipped");
        setState({ phase: "sending" });
        await continueWith({ type: "changed" }, token);
        return;
      case "showing":
        timeline = settleCurrent(timeline, changedStatus(saved.action, saved.confirm === true));
        setState({ phase: "sending" });
        await continueWith({ type: "changed" }, token);
        return;
      case "finished":
        await persist(saved);
        setState({ phase: "finished" });
        return;
      case "stopped":
        await persist(saved);
        setState({ phase: "stopped" });
        return;
      default: {
        const unhandled: never = saved;
        return unhandled;
      }
    }
  };

  return {
    getState: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    resume: () =>
      guarded(async () => {
        const saved = await deps.sessionStore.load();
        if (saved === undefined) return;
        runId = saved.runId;
        shownStep = saved.shownStep;
        timeline = saved.timeline ?? [];
        await resumeStep(saved.step);
      }),
    sendGoal: (goal) =>
      guarded(async () => {
        if (state.phase !== "idle" && state.phase !== "finished" && state.phase !== "stopped") return;
        const token = interrupt();
        cursor = undefined;
        timeline = appendEntry(timeline, { kind: "goal", text: goal });
        if (runId !== undefined && shownStep !== undefined) {
          setState({ phase: "sending" });
          await continueWith({ type: "goal", goal }, token);
          return;
        }
        await send({ endpoint: "start", key: deps.newId(), body: { goal, page: await readPage() } }, token);
      }),
    complete: () =>
      guarded(async () => {
        const current = showing();
        if (current === undefined || current.action.type !== "request") return;
        await settleShowing({ type: "completed" }, "done", true);
      }),
    skip: () =>
      guarded(async () => {
        const current = showing();
        if (current === undefined || current.confirm) return;
        await settleShowing({ type: "skipped" }, "skipped", false);
      }),
    answer: (answer) =>
      guarded(async () => {
        const current = showing();
        if (current?.action.type !== "ask") return;
        const text = answerText(current.action, answer);
        const token = interrupt();
        timeline = appendEntry(settleCurrent(timeline, "done"), { kind: "answer", text });
        const event: RunEvent = { type: "answered", answer };
        await persist({ kind: "settling", event });
        setState({ phase: "sending" });
        await continueWith(event, token);
      }),
    approve: () =>
      guarded(async () => {
        const current = showing();
        if (current === undefined || !current.confirm) return;
        await execute(current.action, interrupt());
      }),
    deny: () =>
      guarded(async () => {
        if (showing()?.confirm !== true) return;
        await settleShowing({ type: "cancelled" }, "skipped", false);
      }),
    cancel: () =>
      guarded(async () => {
        if (state.phase !== "operating") return;
        const token = interrupt();
        timeline = settleCurrent(timeline, "skipped");
        const event: RunEvent = { type: "cancelled" };
        await persist({ kind: "settling", event });
        setState({ phase: "sending" });
        await continueWith(event, token);
      }),
    stop: () =>
      guarded(async () => {
        if (state.phase !== "sending") return;
        interrupt();
        cursor = undefined;
        timeline = appendEntry(settleCurrent(timeline, "skipped"), { kind: "stopped" });
        await persist({ kind: "stopped" });
        setState({ phase: "stopped" });
      }),
    retry: () =>
      guarded(async () => {
        if (state.phase !== "failed" || step?.kind !== "sending") return;
        await send(step.request, interrupt());
      }),
    reset: () =>
      guarded(async () => {
        interrupt();
        await clear();
        setState({ phase: "idle" });
      }),
  };
}

// changedStatus は、表示中の action の後にページの変化を検知したときの、操作の状態を返す。
function changedStatus(action: Action, confirm: boolean): Exclude<CardStatus, "current"> {
  return action.type === "ask" && !confirm ? "skipped" : "waiting";
}

// callApi は、request を runApi で送信した結果を返す。
function callApi(runApi: RunApi, request: PendingRequest): Promise<Outcome<RunResponse>> {
  return request.endpoint === "start"
    ? runApi.startRun(request.body, request.key)
    : runApi.continueRun(request.runId, request.body, request.key);
}

// callWithRetry は、request を送信し、再送できる失敗の場合は同じキーで再送した最後の結果を返す。
async function callWithRetry(
  deps: Pick<RunControllerDeps, "runApi" | "wait">,
  request: PendingRequest,
): Promise<Outcome<RunResponse>> {
  let outcome = await callApi(deps.runApi, request);
  for (let attempt = 1; attempt <= maxRetries && !outcome.ok; attempt++) {
    const { error } = outcome;
    if (!retryableKinds.has(error.kind)) break;
    await deps.wait(error.kind === "busy" ? error.retryAfterSeconds * 1000 : retryIntervalMs * attempt);
    outcome = await callApi(deps.runApi, request);
  }
  return outcome;
}
