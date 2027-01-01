import { messages } from "#/ui/messages.ts";

// UserBubbleProps は、UserBubble の props を表す。
export type UserBubbleProps = Readonly<{ text: string }>;

// UserBubble は、利用者が入力した目的や回答を、右寄せの吹き出しで返す。
export function UserBubble({ text }: UserBubbleProps) {
  return (
    <p class="annai-chat__user">
      <span class="annai-panel__visually-hidden">{messages.you}：</span>
      <span>{text}</span>
    </p>
  );
}
