import { messages } from "#/ui/messages.ts";

// AnnaiMessageProps は、AnnaiMessage の props を表す。tone が error の場合は、エラーのメッセージとして表示する。
export type AnnaiMessageProps = Readonly<{ text: string; tone?: "normal" | "error" }>;

// AnnaiMessage は、annai のメッセージを、吹き出しなしの左寄せで返す。
export function AnnaiMessage({ text, tone = "normal" }: AnnaiMessageProps) {
  return (
    <p class={`annai-chat__annai annai-chat__annai--${tone}`}>
      <span class="annai-panel__visually-hidden">{messages.title}：</span>
      <span>{text}</span>
    </p>
  );
}
