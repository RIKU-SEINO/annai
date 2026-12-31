// AnnaiError は、adapter が返す、想定した失敗を表す。
export type AnnaiError =
  | { readonly kind: "not-found" }
  | { readonly kind: "conflict" }
  | { readonly kind: "retryable" }
  | { readonly kind: "too-large" }
  | { readonly kind: "limit" }
  | { readonly kind: "busy"; readonly retryAfterSeconds: number }
  | { readonly kind: "unavailable" }
  | { readonly kind: "network" };

// Outcome は、adapter の処理の成功か、想定した失敗を表す。
export type Outcome<T, E = AnnaiError> =
  { readonly ok: true; readonly value: T } | { readonly ok: false; readonly error: E };
