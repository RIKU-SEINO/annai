import { type Action, type Answer, isDelegable, isEnding, type StepResult } from "#/model/action.ts";
import type { ActionExecutor } from "#/model/action-executor.ts";
import type { AnnaiError, Outcome } from "#/model/annai-error.ts";
import type { PageReader } from "#/model/page-reader.ts";
import type { RunApi, RunResponse } from "#/model/run-api.ts";
import type { Problem, RunState } from "#/model/run-state.ts";
import { type SendablePage, toSendablePage } from "#/model/sendable-page.ts";
import type { PendingRequest, Session, SessionStore } from "#/model/session-store.ts";
import { answerText, appendAction, appendAnswer, settleCurrent, type Timeline } from "#/model/timeline.ts";

// maxRetries は、送り直す回数の上限を表す。
const maxRetries = 3;

// retryIntervalMs は、送り直すまでに待つ時間の単位を表す。回を重ねるごとに長くする。
const retryIntervalMs = 1000;

// settleMs は、操作の後に画面が変わるのを待つ時間を表す。
const settleMs = 800;

// PhaseState は、目的とタイムラインを添える前の Run の状態を表す。
type PhaseState = RunState extends infer S ? (S extends unknown ? Omit<S, "goal" | "timeline"> : never) : never;

// RunController は、Run を進める順番を表す。
export interface RunController {
  // getState は、いまの Run の状態を返す。
  getState(): RunState;
  // subscribe は、状態が変わるたびに listener を呼び、呼ぶのをやめる関数を返す。
  subscribe(listener: () => void): () => void;
  // resume は、保存した Run があれば、ページが変わった後に続きから進める。
  resume(): Promise<void>;
  // start は、目的 goal と今の画面で Run を始める。
  start(goal: string): Promise<void>;
  // proceed は、利用者が示した操作か、頼まれた操作を終えたことを伝える。
  proceed(): Promise<void>;
  // delegate は、示している操作を annai が代わりに行い、結果を伝える。
  delegate(): Promise<void>;
  // skip は、示している操作をしなかったことを伝える。
  skip(): Promise<void>;
  // answer は、質問への答え answer を伝える。
  answer(answer: Answer): Promise<void>;
  // retry は、失敗したリクエストを同じキーで送り直す。
  retry(): Promise<void>;
  // reset は、Run をやめて、目的を入れる前の状態に戻す。
  reset(): Promise<void>;
}

// RunControllerDeps は、RunController が使う部品を表す。
export type RunControllerDeps = Readonly<{
  pageReader: PageReader;
  runApi: RunApi;
  executor: ActionExecutor;
  sessionStore: SessionStore;
  // newId は、Idempotency-Key に使う ID を生成する。
  newId: () => string;
  // wait は、ms だけ待つ Promise を返す。
  wait: (ms: number) => Promise<void>;
}>;

// retryableKinds は、同じキーで送り直す失敗の種類を表す。
const retryableKinds: ReadonlySet<AnnaiError["kind"]> = new Set(["conflict", "retryable", "network", "busy"]);

// createRunController は、deps を使って Run を進める RunController を生成する。
export function createRunController(deps: RunControllerDeps): RunController {
  let state: RunState = { phase: "idle" };
  let session: Session | undefined;
  let goal: string | undefined;
  let timeline: Timeline = [];
  let stopWatching: (() => void) | undefined;
  const listeners = new Set<() => void>();

  // setState は、状態を next に目的とタイムラインを添えたものにし、購読している listener に知らせる。
  const setState = (next: PhaseState): void => {
    state = next.phase === "idle" ? next : { ...next, timeline, ...(goal === undefined ? {} : { goal }) };
    for (const listener of listeners) listener();
  };

  // persist は、next に目的とタイムラインを添えて保存する。undefined なら保存した Run を消す。
  const persist = async (next: Session | undefined): Promise<void> => {
    session = next === undefined ? next : { ...next, timeline, ...(goal === undefined ? {} : { goal }) };
    if (session === undefined) {
      await deps.sessionStore.clear();
    } else {
      await deps.sessionStore.save(session);
    }
  };

  // unwatch は、利用者の操作の見張りをやめる。
  const unwatch = (): void => {
    stopWatching?.();
    stopWatching = undefined;
  };

  // runIdPart は、保存する Session に入れる run_id を返す。
  const runIdPart = (): { runId?: string } => (session?.runId === undefined ? {} : { runId: session.runId });

  // readPage は、いまの画面を読み取り、送ってよい画面にして返す。
  const readPage = async (): Promise<SendablePage> => toSendablePage(await deps.pageReader.read());

  // show は、action を示している状態にして保存し、利用者が要素を操作するのを見張る。
  const show = async (action: Action, url: string, runId: string | undefined): Promise<void> => {
    await persist({ ...(runId === undefined ? {} : { runId }), step: { kind: "showing", action, url } });
    setState({ phase: "showing", action });
    if (action.type === "click" || action.type === "input") {
      stopWatching = deps.executor.watch(action, () => {
        void guarded(() => finishStep("done"));
      });
    }
  };

  // receive は、返答の操作を、終わる操作なら終わった状態に、それ以外なら示している状態にする。
  const receive = async (response: RunResponse, url: string): Promise<void> => {
    timeline = appendAction(timeline, response.action);
    if (isEnding(response.action.type)) {
      await persist({ runId: response.run_id, step: { kind: "ended", action: response.action } });
      setState({ phase: "ended", action: response.action });
      return;
    }
    await show(response.action, url, response.run_id);
  };

  // fail は、problem で止まった状態にする。送り直せないなら保存した Run を消す。
  const fail = async (problem: Problem, canRetry: boolean): Promise<void> => {
    if (!canRetry) await persist(undefined);
    setState({ phase: "failed", problem, canRetry });
  };

  // send は、request を保存してから送り、返答か失敗に合わせて状態を変える。
  const send = async (request: PendingRequest): Promise<void> => {
    await persist({ ...runIdPart(), step: { kind: "sending", request } });
    setState({ phase: "sending" });
    const outcome = await callWithRetry(deps, request);
    if (!outcome.ok) {
      await fail(outcome.error.kind, retryableKinds.has(outcome.error.kind));
      return;
    }
    await receive(outcome.value, request.body.page.url);
  };

  // continueWith は、result と answer と画面 page で Run を続ける。page がなければ読み取る。
  const continueWith = async (result: StepResult, answer?: Answer, page?: SendablePage): Promise<void> => {
    const runId = session?.runId;
    if (runId === undefined) throw new Error("no run to continue");
    const body = { result, page: page ?? (await readPage()), ...(answer === undefined ? {} : { answer }) };
    await send({ endpoint: "continue", key: deps.newId(), runId, body });
  };

  // finishStep は、操作が終わったことを保存し、画面が変わるのを待ってから続ける。
  // 画面が移るとこのページの処理は止まるので、次のページの resume が保存から続ける。
  const finishStep = async (result: StepResult, answer?: Answer): Promise<void> => {
    unwatch();
    timeline = settleCurrent(timeline, result);
    const step =
      answer === undefined ? { kind: "settling" as const, result } : { kind: "settling" as const, result, answer };
    await persist({ ...runIdPart(), step });
    setState({ phase: "sending" });
    await deps.wait(settleMs);
    await continueWith(result, answer);
  };

  // guarded は、想定していない誤りを、パネルに出せる状態に変える。
  const guarded = async (task: () => Promise<void>): Promise<void> => {
    try {
      await task();
    } catch (error) {
      console.error("annai: unexpected error", error instanceof Error ? error.name : typeof error);
      setState({ phase: "failed", problem: "unexpected", canRetry: session?.step.kind === "sending" });
    }
  };

  // showingAction は、示している操作を返す。示していなければ返さない。
  const showingAction = (): Action | undefined => (state.phase === "showing" ? state.action : undefined);

  // resumeShowing は、ページが変わる前に示していた action の結果を、新しい画面から決めて続ける。
  const resumeShowing = async (action: Action, url: string): Promise<void> => {
    const page = await readPage();
    if (action.type === "click" || action.type === "input") {
      timeline = settleCurrent(timeline, "skipped");
      await continueWith("skipped", undefined, page);
      return;
    }
    if (action.type === "back") {
      const result = page.url === url ? "skipped" : "done";
      timeline = settleCurrent(timeline, result);
      await continueWith(result, undefined, page);
      return;
    }
    await show(withoutTarget(action), page.url, session?.runId);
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
        session = saved;
        goal = saved?.goal;
        timeline = saved?.timeline ?? [];
        if (saved === undefined) return;
        const { step } = saved;
        switch (step.kind) {
          case "sending":
            await send(step.request);
            return;
          case "settling":
            timeline = settleCurrent(timeline, step.result);
            await continueWith(step.result, step.answer);
            return;
          case "showing":
            await resumeShowing(step.action, step.url);
            return;
          case "ended":
            setState({ phase: "ended", action: step.action });
            return;
          default: {
            const unhandled: never = step;
            return unhandled;
          }
        }
      }),
    start: (nextGoal) =>
      guarded(async () => {
        unwatch();
        session = undefined;
        goal = nextGoal;
        timeline = [];
        await send({ endpoint: "start", key: deps.newId(), body: { goal: nextGoal, page: await readPage() } });
      }),
    proceed: () =>
      guarded(async () => {
        if (showingAction() === undefined) return;
        await finishStep("done");
      }),
    delegate: () =>
      guarded(async () => {
        const action = showingAction();
        if (action === undefined || !isDelegable(action.type)) return;
        unwatch();
        await persist({ ...runIdPart(), step: { kind: "settling", result: "done" } });
        setState({ phase: "sending" });
        const result = await deps.executor.execute(action);
        timeline = settleCurrent(timeline, result);
        if (result === "failed") {
          await continueWith("failed");
          return;
        }
        await deps.wait(settleMs);
        await continueWith("done");
      }),
    skip: () =>
      guarded(async () => {
        if (showingAction() === undefined) return;
        unwatch();
        timeline = settleCurrent(timeline, "skipped");
        await continueWith("skipped");
      }),
    answer: (answer) =>
      guarded(async () => {
        const action = showingAction();
        if (action?.type !== "ask") return;
        timeline = appendAnswer(settleCurrent(timeline, "done"), answerText(action, answer));
        await continueWith("done", answer);
      }),
    retry: () =>
      guarded(async () => {
        if (session?.step.kind !== "sending") return;
        await send(session.step.request);
      }),
    reset: () =>
      guarded(async () => {
        unwatch();
        goal = undefined;
        timeline = [];
        await persist(undefined);
        setState({ phase: "idle" });
      }),
  };
}

// callApi は、request を runApi で送った結果を返す。
function callApi(runApi: RunApi, request: PendingRequest): Promise<Outcome<RunResponse>> {
  return request.endpoint === "start"
    ? runApi.startRun(request.body, request.key)
    : runApi.continueRun(request.runId, request.body, request.key);
}

// callWithRetry は、request を送り、送り直せる失敗なら同じキーで送り直した最後の結果を返す。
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

// withoutTarget は、番号を除いた action を返す。
function withoutTarget(action: Action): Action {
  const { target, ...rest } = action;
  return target === undefined ? action : rest;
}
