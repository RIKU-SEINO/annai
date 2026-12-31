import type { components } from "#/api-types/openapi.ts";
import type { Answer, StepResult } from "#/model/action.ts";
import type { Outcome } from "#/model/annai-error.ts";
import type { SendablePage } from "#/model/sendable-page.ts";

// RunResponse は、Run を始めるか続けたときの返答を表す。
export type RunResponse = components["schemas"]["RunResponse"];

// StartRunBody は、Run を始めるリクエストの本文を表す。
export type StartRunBody = Readonly<{ goal: string; page: SendablePage }>;

// ContinueRunBody は、Run を続けるリクエストの本文を表す。
export type ContinueRunBody = Readonly<{ result: StepResult; answer?: Answer; page: SendablePage }>;

// RunApi は、annai API を呼ぶ部品を表す。
// key は Idempotency-Key で、送り直すときは同じ値を渡す。
export interface RunApi {
  // startRun は、Run を始めるリクエストを送り、その結果を返す。
  startRun(body: StartRunBody, key: string): Promise<Outcome<RunResponse>>;
  // continueRun は、Run runId を続けるリクエストを送り、その結果を返す。
  continueRun(runId: string, body: ContinueRunBody, key: string): Promise<Outcome<RunResponse>>;
}
