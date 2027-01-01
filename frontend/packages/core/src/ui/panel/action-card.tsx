import type { Action } from "#/model/action.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { CardStatus } from "#/model/timeline.ts";
import { cardTitles, statusLabels, statusSymbols } from "#/ui/messages.ts";
import { ActionButtons, type ButtonsKind } from "#/ui/panel/action-buttons.tsx";

// ActionCardProps は、ActionCard の props を表す。
export type ActionCardProps = Readonly<{
  action: Action;
  status: CardStatus;
  // buttons は、表示中の操作に表示するボタンの組を表す。表示中でない操作では省略する。
  buttons?: ButtonsKind;
  controller: RunController;
}>;

// ActionCard は、操作の状態の記号と見出しの行を返す。表示中の操作には、その行の下にボタンも返す。
export function ActionCard({ action, status, buttons, controller }: ActionCardProps) {
  return (
    <div class={`annai-chat__card annai-chat__card--${status}`}>
      <div class="annai-chat__card-head">
        <span class="annai-chat__card-symbol" aria-hidden="true">
          {statusSymbols[status]}
        </span>
        <span class="annai-chat__card-title">{action.label ?? cardTitles[action.type]}</span>
        <span class="annai-panel__visually-hidden">{statusLabels[status]}</span>
      </div>
      {buttons !== undefined && <ActionButtons kind={buttons} controller={controller} />}
    </div>
  );
}
