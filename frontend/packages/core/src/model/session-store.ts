import type { Action, Answer, StepResult } from "#/model/action.ts";
import type { ContinueRunBody, StartRunBody } from "#/model/run-api.ts";
import type { Timeline } from "#/model/timeline.ts";

// PendingRequest は、レスポンスをまだ受け取っていないリクエストを表す。
// ページが遷移しても、同じキーと本文で再送できるように保存する。
export type PendingRequest =
  | Readonly<{ endpoint: "start"; key: string; body: StartRunBody }>
  | Readonly<{ endpoint: "continue"; key: string; runId: string; body: ContinueRunBody }>;

// SessionStep は、保存する Run の段階を表す。
export type SessionStep =
  | Readonly<{ kind: "sending"; request: PendingRequest }>
  | Readonly<{ kind: "showing"; action: Action; url: string }>
  | Readonly<{ kind: "settling"; result: StepResult; answer?: Answer }>
  | Readonly<{ kind: "ended"; action: Action }>;

// Session は、ページが遷移しても継続するために保存する Run を表す。goal は、Run を開始した目的を表す。
export type Session = Readonly<{ runId?: string; goal?: string; timeline?: Timeline; step: SessionStep }>;

// SessionStore は、Session を保存するインターフェースを表す。
// 保存先は、ブラウザを閉じると削除されるストレージにする。
export interface SessionStore {
  // load は、保存した Session を返す。
  load(): Promise<Session | undefined>;
  // save は、session を保存する。
  save(session: Session): Promise<void>;
  // clear は、保存した Session を削除する。
  clear(): Promise<void>;
}

// RawSessionStore は、core を組み込むアプリが用意する、検証する前の Session の保存先を表す。
export interface RawSessionStore {
  // load は、保存した値を、形式を検証せずに返す。
  load(): Promise<unknown>;
  // save は、session を保存する。
  save(session: Session): Promise<void>;
  // clear は、保存した値を削除する。
  clear(): Promise<void>;
}
