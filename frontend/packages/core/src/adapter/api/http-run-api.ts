import createClient from "openapi-fetch";
import * as v from "valibot";
import { RunResponseSchema, toAction } from "#/adapter/api/action-schema.ts";
import { toAnnaiError } from "#/adapter/api/problem.ts";
import type { paths } from "#/api-types/openapi.ts";
import type { AnnaiError, Outcome } from "#/model/annai-error.ts";
import type { RunApi, RunResponse } from "#/model/run-api.ts";

// HttpRunApiOptions は、createHttpRunApi の設定を表す。
export type HttpRunApiOptions = Readonly<{
  // baseUrl は、annai API の URL を表す。
  baseUrl: string;
  // fetch は、リクエストを送信する関数を表す。
  fetch: typeof globalThis.fetch;
}>;

// SentResponse は、openapi-fetch が返す結果のうち、使う項目を表す。
type SentResponse = Readonly<{ data?: unknown; error?: unknown; response: Response }>;

// createHttpRunApi は、HTTP で annai API を呼ぶ RunApi を生成する。
export function createHttpRunApi(options: HttpRunApiOptions): RunApi {
  const client = createClient<paths>({ baseUrl: options.baseUrl, fetch: options.fetch });
  return {
    startRun: (body, key) => send(() => client.POST("/runs", { params: { header: { "Idempotency-Key": key } }, body })),
    continueRun: (runId, body, key) =>
      send(() =>
        client.POST("/runs/{run_id}/steps", {
          params: { header: { "Idempotency-Key": key }, path: { run_id: runId } },
          body,
        }),
      ),
  };
}

// send は、request を送信し、レスポンスを検証した結果を返す。
async function send(request: () => Promise<SentResponse>): Promise<Outcome<RunResponse>> {
  let sent: SentResponse;
  try {
    sent = await request();
  } catch {
    return failure({ kind: "network" });
  }
  const { response } = sent;
  if (response.ok) {
    const parsed = v.parse(RunResponseSchema, sent.data);
    const value: RunResponse = {
      run_id: parsed.run_id,
      step: parsed.step,
      action: toAction(parsed.action),
      ...(parsed.previous_done === undefined ? {} : { previous_done: parsed.previous_done }),
    };
    return { ok: true, value };
  }
  const problem = v.safeParse(ProblemTypeSchema, sent.error);
  if (!problem.success) throw new Error(`unexpected error response: ${response.status}`);
  return failure(toAnnaiError(problem.output.type, response.headers.get("Retry-After")));
}

// ProblemTypeSchema は、RFC 9457 のエラーの本文のうち、type を検証する。
const ProblemTypeSchema = v.object({ type: v.string() });

// failure は、error で失敗した Outcome を返す。
function failure(error: AnnaiError): Outcome<RunResponse> {
  return { ok: false, error };
}
