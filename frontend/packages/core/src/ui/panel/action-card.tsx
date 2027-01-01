import type { Action } from "#/model/action.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { CardStatus } from "#/model/timeline.ts";
import { cardTitles, statusLabels, statusSymbols } from "#/ui/messages.ts";
import { ActionButtons } from "#/ui/panel/action-buttons.tsx";

// ActionCardProps は、ActionCard の props を表す。active の場合は、操作のボタンを表示する。
export type ActionCardProps = Readonly<{
  action: Action;
  status: CardStatus;
  active: boolean;
  controller: RunController;
}>;

// ActionCard は、annai が表示した操作の状態の記号と見出しを返す。表示中の操作には、操作のボタンも返す。
export function ActionCard({ action, status, active, controller }: ActionCardProps) {
  return (
    <div class={`annai-chat__card annai-chat__card--${status}`}>
      <div class="annai-chat__card-head">
        <span class="annai-chat__card-symbol" aria-hidden="true">
          {statusSymbols[status]}
        </span>
        <span class="annai-chat__card-title">{action.label ?? cardTitles[action.type]}</span>
        <span class="annai-panel__visually-hidden">{statusLabels[status]}</span>
      </div>
      {active && <ActionButtons action={action} controller={controller} />}
    </div>
  );
}
