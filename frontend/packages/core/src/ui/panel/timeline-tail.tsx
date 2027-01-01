import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { messages, problemMessages } from "#/ui/messages.ts";
import { AnnaiMessage } from "#/ui/panel/annai-message.tsx";
import { TypingIndicator } from "#/ui/panel/typing-indicator.tsx";

// TimelineTailProps は、TimelineTail の props を表す。
export type TimelineTailProps = Readonly<{ state: RunState; controller: RunController }>;

// TimelineTail は、Run の状態に応じて、タイムラインの末尾に表示する要素を返す。
export function TimelineTail({ state, controller }: TimelineTailProps) {
  switch (state.phase) {
    case "sending":
      return <TypingIndicator />;
    case "finished":
    case "stopped":
      return (
        <div class="annai-panel__actions">
          <button type="button" class="annai-panel__secondary" onClick={() => void controller.reset()}>
            {messages.restart}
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
    case "operating":
    case "showing":
      return null;
    default: {
      const unhandled: never = state;
      return unhandled;
    }
  }
}
