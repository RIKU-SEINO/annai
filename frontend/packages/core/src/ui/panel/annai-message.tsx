import { messages } from "#/ui/messages.ts";

// AnnaiMessageProps は、AnnaiMessage に渡すものを表す。tone が error なら、止まった知らせとして出す。
export type AnnaiMessageProps = Readonly<{ text: string; tone?: "normal" | "error" }>;

// AnnaiMessage は、annai の発言を、吹き出しを付けずに左に寄せて返す。
export function AnnaiMessage({ text, tone = "normal" }: AnnaiMessageProps) {
  return (
    <p class={`annai-chat__annai annai-chat__annai--${tone}`}>
      <span class="annai-panel__visually-hidden">{messages.title}：</span>
      <span>{text}</span>
    </p>
  );
}
