import { useLayoutEffect, useRef, useState } from "preact/hooks";
import type { RunController } from "#/model/run-controller.ts";
import { acceptedInput, type InputKind, type RunState } from "#/model/run-state.ts";
import { messages } from "#/ui/messages.ts";

// textMaxLength は、目的と自由記述の回答の長さの上限を表す（設計の api.md）。
const textMaxLength = 500;

// modeTexts は、入力の種類ごとの、入力欄のラベルとプレースホルダーを表す。
const modeTexts: Readonly<Record<InputKind, Readonly<{ label: string; placeholder: string }>>> = {
  goal: { label: messages.goalLabel, placeholder: messages.goalPlaceholder },
  answer: { label: messages.answerLabel, placeholder: messages.answerPlaceholder },
  none: { label: messages.composerOff, placeholder: messages.composerOff },
};

// ComposerProps は、Composer の props を表す。
export type ComposerProps = Readonly<{ state: RunState; controller: RunController }>;

// Composer は、パネルの下部に配置する、目的か質問への回答を入力して送信する入力欄を返す。
// Enter で送信し、Shift+Enter と IME の変換中の Enter では送信しない。応答を待つ間は、送信ボタンを停止ボタンに変える。
export function Composer({ state, controller }: ComposerProps) {
  const [text, setText] = useState("");
  const mode = acceptedInput(state);
  const trimmed = text.trim();
  const canSend = mode !== "none" && trimmed !== "";
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const [multiline, setMultiline] = useState(false);

  useLayoutEffect(() => {
    const textarea = textareaRef.current;
    if (textarea === null) return;
    setMultiline(fitToContent(textarea));
  }, [text]);

  // submit は、入力した文を、受け付けている入力の種類に応じて controller に渡し、入力欄を空にする。
  const submit = (): void => {
    if (!canSend) return;
    if (mode === "goal") void controller.sendGoal(trimmed);
    if (mode === "answer") void controller.answer({ text: trimmed });
    setText("");
  };

  return (
    <form
      class={`annai-chat__composer${multiline ? " annai-chat__composer--multiline" : ""}`}
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <textarea
        ref={textareaRef}
        rows={1}
        value={text}
        maxLength={textMaxLength}
        disabled={mode === "none"}
        aria-label={modeTexts[mode].label}
        placeholder={modeTexts[mode].placeholder}
        onInput={(event) => setText(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key !== "Enter" || event.shiftKey || event.isComposing || event.keyCode === 229) return;
          event.preventDefault();
          submit();
        }}
      />
      {state.phase === "sending" ? (
        <button
          type="button"
          class="annai-chat__send"
          aria-label={messages.stop}
          onClick={() => void controller.stop()}
        >
          <StopIcon />
        </button>
      ) : (
        <button type="submit" class="annai-chat__send" aria-label={messages.send} disabled={!canSend}>
          <SendIcon />
        </button>
      )}
    </form>
  );
}

// fitToContent は、入力欄の高さを中身に合わせ、2行以上あるかを返す。
// 高さの上限は CSS の max-height で決め、超えた分は入力欄の中でスクロールする。
function fitToContent(textarea: HTMLTextAreaElement): boolean {
  textarea.style.height = "auto";
  textarea.style.height = `${textarea.scrollHeight}px`;
  const lineHeight = Number.parseFloat(getComputedStyle(textarea).lineHeight);
  if (Number.isNaN(lineHeight)) return false;
  return textarea.scrollHeight > lineHeight * 1.5;
}

// SendIcon は、送信ボタンに表示する上向きの矢印のアイコンを返す。
function SendIcon() {
  return (
    <svg viewBox="0 0 16 16" width="1em" height="1em" aria-hidden="true" focusable="false">
      <path
        d="M8 13V3M3.5 7.5 8 3l4.5 4.5"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
  );
}

// StopIcon は、停止ボタンに表示する四角のアイコンを返す。
function StopIcon() {
  return (
    <svg viewBox="0 0 16 16" width="1em" height="1em" aria-hidden="true" focusable="false">
      <rect x="4" y="4" width="8" height="8" rx="1" fill="currentColor" />
    </svg>
  );
}
