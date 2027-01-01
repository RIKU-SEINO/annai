import * as v from "valibot";
import { ActionSchema, toAction } from "#/adapter/api/action-schema.ts";
import { toSendablePage } from "#/model/sendable-page.ts";
import type { RawSessionStore, Session, SessionStore } from "#/model/session-store.ts";
import { maxTimelineEntries } from "#/model/timeline.ts";

const PageSchema = v.pipe(
  v.object({ url: v.string(), title: v.string(), format: v.string(), content: v.string() }),
  v.transform(toSendablePage),
);

const StepResultSchema = v.picklist(["done", "skipped", "failed"]);

const AnswerSchema = v.union([
  v.object({ option: v.pipe(v.number(), v.integer(), v.minValue(0)) }),
  v.object({ text: v.string() }),
]);

const StoredActionSchema = v.pipe(ActionSchema, v.transform(toAction));

const PendingRequestSchema = v.variant("endpoint", [
  v.object({
    endpoint: v.literal("start"),
    key: v.string(),
    body: v.object({ goal: v.string(), page: PageSchema }),
  }),
  v.object({
    endpoint: v.literal("continue"),
    key: v.string(),
    runId: v.string(),
    body: v.object({ result: StepResultSchema, answer: v.exactOptional(AnswerSchema), page: PageSchema }),
  }),
]);

const SessionStepSchema = v.variant("kind", [
  v.object({ kind: v.literal("sending"), request: PendingRequestSchema }),
  v.object({ kind: v.literal("showing"), action: StoredActionSchema, url: v.string() }),
  v.object({ kind: v.literal("settling"), result: StepResultSchema, answer: v.exactOptional(AnswerSchema) }),
  v.object({ kind: v.literal("ended"), action: StoredActionSchema }),
]);

const TimelineEntrySchema = v.variant("kind", [
  v.object({
    kind: v.literal("action"),
    action: StoredActionSchema,
    status: v.picklist(["current", "done", "skipped", "failed"]),
  }),
  v.object({ kind: v.literal("answer"), text: v.string() }),
]);

const TimelineSchema = v.pipe(v.array(TimelineEntrySchema), v.maxLength(maxTimelineEntries));

// SessionSchema は、保存した Session を検証する。
// 保存した画面も、送信する前と同じく toSendablePage で検証する。
const SessionSchema = v.object({
  runId: v.exactOptional(v.string()),
  goal: v.exactOptional(v.string()),
  timeline: v.exactOptional(TimelineSchema),
  step: SessionStepSchema,
});

// parseSession は、保存した値 value を検証した Session を返す。形式が合わなければ undefined を返す。
export function parseSession(value: unknown): Session | undefined {
  try {
    const result = v.safeParse(SessionSchema, value);
    return result.success ? result.output : undefined;
  } catch {
    return undefined;
  }
}

// createValidatingSessionStore は、raw から読み込んだ値を検証し、形式が合わない値を削除する SessionStore を生成する。
export function createValidatingSessionStore(raw: RawSessionStore): SessionStore {
  return {
    load: async () => {
      const value = await raw.load();
      if (value === undefined) return undefined;
      const session = parseSession(value);
      if (session === undefined) await raw.clear();
      return session;
    },
    save: (session) => raw.save(session),
    clear: () => raw.clear(),
  };
}
