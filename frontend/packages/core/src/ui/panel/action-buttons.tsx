import { type Action, isDelegable } from "#/model/action.ts";
import type { RunController } from "#/model/run-controller.ts";
import { messages } from "#/ui/messages.ts";

// ActionButtonsProps は、ActionButtons の props を表す。
export type ActionButtonsProps = Readonly<{ action: Action; controller: RunController }>;

// ActionButtons は、表示した操作に対する、完了、代行、スキップのボタンを返す。
export function ActionButtons({ action, controller }: ActionButtonsProps) {
  return (
    <div class="annai-panel__actions">
      {action.type === "request" && (
        <button type="button" onClick={() => void controller.proceed()}>
          {messages.done}
        </button>
      )}
      {isDelegable(action.type) && (
        <button type="button" onClick={() => void controller.delegate()}>
          {action.type === "back" ? messages.back : messages.delegate}
        </button>
      )}
      <button type="button" class="annai-panel__secondary" onClick={() => void controller.skip()}>
        {messages.skip}
      </button>
    </div>
  );
}
