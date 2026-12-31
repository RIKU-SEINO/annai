import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { messages, problemMessages } from "#/ui/messages.ts";
import { AnnaiMessage } from "#/ui/panel/annai-message.tsx";
import { TypingIndicator } from "#/ui/panel/typing-indicator.tsx";

// TimelineTailProps は、TimelineTail に渡すものを表す。
export type TimelineTailProps = Readonly<{ state: RunState; controller: RunController }>;

// TimelineTail は、タイムラインの最後に、待っている印、始め直すボタン、止まった知らせのうち、状態に合うものを返す。
export function TimelineTail({ state, controller }: TimelineTailProps) {
  switch (state.phase) {
    case "sending":
      return <TypingIndicator />;
    case "ended":
      return (
        <div class="annai-panel__actions">
          <button type="button" onClick={() => void controller.reset()}>
            {messages.startOver}
          </button>
        </div>
      );
    case "failed":
      return (
        <>
          <AnnaiMessage text={problemMessages[state.problem]} tone="error" />
          <div class="annai-panel__actions">
            {state.canRetry && (
              <button type="button" onClick={() => void controller.retry()}>
                {messages.retry}
              </button>
            )}
            <button type="button" class="annai-panel__secondary" onClick={() => void controller.reset()}>
              {messages.restart}
            </button>
          </div>
        </>
      );
    case "idle":
    case "showing":
      return null;
    default: {
      const unhandled: never = state;
      return unhandled;
    }
  }
}
