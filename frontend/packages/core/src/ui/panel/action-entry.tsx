import type { Action } from "#/model/action.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { CardStatus } from "#/model/timeline.ts";
import { ActionCard } from "#/ui/panel/action-card.tsx";
import { AnnaiMessage } from "#/ui/panel/annai-message.tsx";
import { AskOptionList } from "#/ui/panel/ask-option-list.tsx";

// ActionEntryProps は、ActionEntry の props を表す。active の場合は、表示中の操作として回答や操作を受け付ける。
export type ActionEntryProps = Readonly<{
  action: Action;
  status: CardStatus;
  active: boolean;
  controller: RunController;
}>;

// ActionEntry は、タイムラインの1つの操作を、annai の説明と、操作のカードか質問の選択肢にして返す。
export function ActionEntry({ action, status, active, controller }: ActionEntryProps) {
  switch (action.type) {
    case "ask":
      return (
        <>
          <AnnaiMessage text={action.message} />
          {active && (
            <AskOptionList options={action.options ?? []} onAnswer={(answer) => void controller.answer(answer)} />
          )}
        </>
      );
    case "finish":
    case "unable":
      return <AnnaiMessage text={action.message} />;
    case "click":
    case "input":
    case "back":
    case "request":
      return (
        <>
          <AnnaiMessage text={action.message} />
          <ActionCard action={action} status={status} active={active} controller={controller} />
        </>
      );
    default: {
      const unhandled: never = action.type;
      return unhandled;
    }
  }
}
