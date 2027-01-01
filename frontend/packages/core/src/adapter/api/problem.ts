import type { AnnaiError } from "#/model/annai-error.ts";

// defaultRetryAfterSeconds は、Retry-After がないときに待機する秒数を表す。
export const defaultRetryAfterSeconds = 5;

// problemPrefix は、RFC 9457 の type の接頭辞を表す。
const problemPrefix = "/problems/";

// kindByName は、type の名前ごとの AnnaiError の kind を表す。
// busy は Retry-After を読むため、この表に含めず別に扱う。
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
// クライアントのエラーを表す type と未知の type は、再送しても解消しないため throw する。
export function toAnnaiError(type: string, retryAfter: string | null): AnnaiError {
  const name = type.startsWith(problemPrefix) ? type.slice(problemPrefix.length) : type;
  if (name === "busy") return { kind: "busy", retryAfterSeconds: parseRetryAfter(retryAfter) };
  const kind = kindByName.get(name);
  if (kind === undefined) throw new Error(`unexpected problem type: ${name}`);
  return { kind };
}

// parseRetryAfter は、Retry-After の値 value を待機する秒数に変換して返す。
// 値には秒数のほかに日時の形式もある（RFC 9110）。解析できなければ既定の秒数を返す。
export function parseRetryAfter(value: string | null): number {
  if (value === null || value.trim() === "") return defaultRetryAfterSeconds;
  const trimmed = value.trim();
  if (/^\d+$/.test(trimmed)) return Number(trimmed);
  const date = /[a-z]/i.test(trimmed) ? Date.parse(trimmed) : Number.NaN;
  if (Number.isNaN(date)) return defaultRetryAfterSeconds;
  return Math.max(0, Math.ceil((date - Date.now()) / 1000));
}
