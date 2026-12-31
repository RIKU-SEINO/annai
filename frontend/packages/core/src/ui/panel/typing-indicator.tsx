import { messages } from "#/ui/messages.ts";

// TypingIndicator は、返答を待っている間に出す、考えていることを示す文と点を返す。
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
