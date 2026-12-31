import type { Action, Answer, StepResult } from "#/model/action.ts";
import type { ContinueRunBody, StartRunBody } from "#/model/run-api.ts";
import type { Timeline } from "#/model/timeline.ts";

// PendingRequest は、返答をまだ受け取っていないリクエストを表す。
// ページが変わっても、同じキーと本文で送り直せるように残す。
export type PendingRequest =
  | Readonly<{ endpoint: "start"; key: string; body: StartRunBody }>
  | Readonly<{ endpoint: "continue"; key: string; runId: string; body: ContinueRunBody }>;

// SessionStep は、保存する Run の進み具合を表す。
export type SessionStep =
  | Readonly<{ kind: "sending"; request: PendingRequest }>
  | Readonly<{ kind: "showing"; action: Action; url: string }>
  | Readonly<{ kind: "settling"; result: StepResult; answer?: Answer }>
  | Readonly<{ kind: "ended"; action: Action }>;

// Session は、ページが変わっても続けるために保存する Run を表す。goal は、Run を始めた目的を表す。
export type Session = Readonly<{ runId?: string; goal?: string; timeline?: Timeline; step: SessionStep }>;

// SessionStore は、Session を保存する部品を表す。ブラウザを閉じると消える保存先に置く。
export interface SessionStore {
  // load は、保存した Session を返す。なければ返さない。
  load(): Promise<Session | undefined>;
  // save は、session を保存する。
  save(session: Session): Promise<void>;
  // clear は、保存した Session を消す。
  clear(): Promise<void>;
}

// RawSessionStore は、動かす側が用意する、検証する前の Session の保存先を表す。
export interface RawSessionStore {
  // load は、保存した値を、形を確かめずに返す。なければ undefined を返す。
  load(): Promise<unknown>;
  // save は、session を保存する。
  save(session: Session): Promise<void>;
  // clear は、保存した値を消す。
  clear(): Promise<void>;
}
