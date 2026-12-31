import { messages } from "#/ui/messages.ts";

// UserBubbleProps は、UserBubble に渡すものを表す。
export type UserBubbleProps = Readonly<{ text: string }>;

// UserBubble は、利用者が書いた目的や答えを、右に寄せた吹き出しで返す。
export function UserBubble({ text }: UserBubbleProps) {
  return (
    <p class="annai-chat__user">
      <span class="annai-panel__visually-hidden">{messages.you}：</span>
      <span>{text}</span>
    </p>
  );
}
