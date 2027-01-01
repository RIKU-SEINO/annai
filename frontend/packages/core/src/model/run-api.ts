import type { components } from "#/api-types/openapi.ts";
import type { Answer, StepResult } from "#/model/action.ts";
import type { Outcome } from "#/model/annai-error.ts";
import type { SendablePage } from "#/model/sendable-page.ts";

// RunResponse は、Run を開始または継続したときのレスポンスを表す。
export type RunResponse = components["schemas"]["RunResponse"];

// StartRunBody は、Run を開始するリクエストの本文を表す。
export type StartRunBody = Readonly<{ goal: string; page: SendablePage }>;

// ContinueRunBody は、Run を継続するリクエストの本文を表す。
export type ContinueRunBody = Readonly<{ result: StepResult; answer?: Answer; page: SendablePage }>;

// RunApi は、annai API を呼ぶインターフェースを表す。
// key は Idempotency-Key で、再送するときは同じ値を渡す。
export interface RunApi {
  // startRun は、Run を開始するリクエストを送信し、その結果を返す。
  startRun(body: StartRunBody, key: string): Promise<Outcome<RunResponse>>;
  // continueRun は、Run runId を継続するリクエストを送信し、その結果を返す。
  continueRun(runId: string, body: ContinueRunBody, key: string): Promise<Outcome<RunResponse>>;
}
