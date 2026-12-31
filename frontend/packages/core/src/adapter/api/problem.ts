import type { AnnaiError } from "#/model/annai-error.ts";

// defaultRetryAfterSeconds は、Retry-After がないときに待つ秒数を表す。
export const defaultRetryAfterSeconds = 5;

// problemPrefix は、RFC 9457 の type の前に付く部分を表す。
const problemPrefix = "/problems/";

// kindByName は、type の名前ごとの AnnaiError の kind を表す。busy は Retry-After を読むので別に扱う。
const kindByName: ReadonlyMap<string, Exclude<AnnaiError["kind"], "busy" | "network">> = new Map([
  ["run-not-found", "not-found"],
  ["run-ended", "not-found"],
  ["run-conflict", "conflict"],
  ["request-in-progress", "conflict"],
  ["internal", "retryable"],
  ["invalid-answer", "retryable"],
  ["page-too-large", "too-large"],
  ["request-too-large", "too-large"],
  ["limit-exceeded", "limit"],
  ["unavailable", "unavailable"],
]);

// toAnnaiError は、エラーの type と Retry-After から AnnaiError を返す。
// こちらの誤りを表す type と知らない type は、送り直しても直らないので throw する。
export function toAnnaiError(type: string, retryAfter: string | null): AnnaiError {
  const name = type.startsWith(problemPrefix) ? type.slice(problemPrefix.length) : type;
  if (name === "busy") return { kind: "busy", retryAfterSeconds: parseRetryAfter(retryAfter) };
  const kind = kindByName.get(name);
  if (kind === undefined) throw new Error(`unexpected problem type: ${name}`);
  return { kind };
}

// parseRetryAfter は、Retry-After の値 value を待つ秒数にして返す。
// 秒数のほかに日時の形もある（RFC 9110）。読めなければ決めた秒数を返す。
export function parseRetryAfter(value: string | null): number {
  if (value === null || value.trim() === "") return defaultRetryAfterSeconds;
  const trimmed = value.trim();
  if (/^\d+$/.test(trimmed)) return Number(trimmed);
  const date = /[a-z]/i.test(trimmed) ? Date.parse(trimmed) : Number.NaN;
  if (Number.isNaN(date)) return defaultRetryAfterSeconds;
  return Math.max(0, Math.ceil((date - Date.now()) / 1000));
}
