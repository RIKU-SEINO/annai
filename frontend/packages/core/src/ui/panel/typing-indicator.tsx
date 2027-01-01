import { messages } from "#/ui/messages.ts";

// TypingIndicator は、レスポンスを待機している間に表示する、処理中を表す文とアニメーションの点を返す。
export function TypingIndicator() {
  return (
    <p class="annai-chat__typing">
      {messages.sending}
      <span class="annai-chat__dots" aria-hidden="true">
        <span />
        <span />
        <span />
      </span>
    </p>
  );
}
