import type { Action } from "#/model/action.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { CardStatus } from "#/model/timeline.ts";
import { messages } from "#/ui/messages.ts";
import type { ButtonsKind } from "#/ui/panel/action-buttons.tsx";
import { ActionCard } from "#/ui/panel/action-card.tsx";
import { AnnaiMessage } from "#/ui/panel/annai-message.tsx";
import { AskOptionList } from "#/ui/panel/ask-option-list.tsx";

// ActionEntryProps は、ActionEntry の props を表す。
export type ActionEntryProps = Readonly<{
  action: Action;
  status: CardStatus;
  // active は、表示中の操作であり、回答や操作を受け付けることを表す。
  active: boolean;
  // operating は、annai が実行する前の operate であることを表す。
  operating: boolean;
  // confirm は、元に戻せないおそれがあるため、実行する前に利用者に確認している operate であることを表す。
  confirm: boolean;
  controller: RunController;
}>;

// ActionEntry は、タイムラインの1つの操作を、annai の説明と、操作の行か質問の選択肢にして返す。
export function ActionEntry({ action, status, active, operating, confirm, controller }: ActionEntryProps) {
  switch (action.type) {
    case "ask":
      return (
        <>
          <AnnaiMessage text={action.message} />
          {active && (
            <>
              <AskOptionList options={action.options ?? []} onAnswer={(answer) => void controller.answer(answer)} />
              <button type="button" class="annai-panel__link" onClick={() => void controller.skip()}>
                {messages.skipQuestion}
              </button>
            </>
          )}
        </>
      );
    case "finish":
      return <AnnaiMessage text={action.message} />;
    case "operate":
    case "request":
      return (
        <>
          <AnnaiMessage text={action.message} />
          {confirm && <AnnaiMessage text={messages.irreversible} />}
          <ActionCard
            action={action}
            status={status}
            {...(active ? { buttons: buttonsKind(operating, confirm) } : {})}
            controller={controller}
          />
        </>
      );
    default: {
      const unhandled: never = action.type;
      return unhandled;
    }
  }
}

// buttonsKind は、表示中の operate か request に表示するボタンの組を返す。
function buttonsKind(operating: boolean, confirm: boolean): ButtonsKind {
  if (operating) return "operating";
  return confirm ? "confirm" : "request";
}
