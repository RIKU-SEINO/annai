import type { RunController } from "#/model/run-controller.ts";
import { messages } from "#/ui/messages.ts";

// ButtonsKind は、表示するボタンの組を表す。
// operating は annai が実行する前の operate を、confirm は実行する前に確認している operate を、request は依頼を表す。
export type ButtonsKind = "operating" | "confirm" | "request";

// ActionButtonsProps は、ActionButtons の props を表す。
export type ActionButtonsProps = Readonly<{ kind: ButtonsKind; controller: RunController }>;

// ActionButtons は、表示中の操作に対するボタンを返す。
export function ActionButtons({ kind, controller }: ActionButtonsProps) {
  if (kind === "operating") {
    return (
      <button type="button" class="annai-panel__link" onClick={() => void controller.cancel()}>
        {messages.cancel}
      </button>
    );
  }
  if (kind === "confirm") {
    return (
      <div class="annai-panel__actions">
        <button type="button" onClick={() => void controller.approve()}>
          {messages.approve}
        </button>
        <button type="button" class="annai-panel__secondary" onClick={() => void controller.deny()}>
          {messages.deny}
        </button>
      </div>
    );
  }
  return (
    <>
      <div class="annai-panel__actions">
        <button type="button" onClick={() => void controller.complete()}>
          {messages.done}
        </button>
      </div>
      <button type="button" class="annai-panel__link" onClick={() => void controller.skip()}>
        {messages.skipOperation}
      </button>
    </>
  );
}
