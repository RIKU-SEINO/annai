import { messages, problemMessages } from "#/ui/messages.ts";
import panelCss from "#/ui/panel/panel.css?inline";

// ErrorFallbackProps は、ErrorFallback の props を表す。
export type ErrorFallbackProps = Readonly<{
  // onClose は、閉じるボタンのクリックを受け取る。
  onClose: () => void;
}>;

// ErrorFallback は、描画中に想定していないエラーが起きたときのメッセージと、閉じるボタンを返す。
export function ErrorFallback({ onClose }: ErrorFallbackProps) {
  return (
    <div class="annai-fallback" role="alert">
      <style>{panelCss}</style>
      <p>{problemMessages.unexpected}</p>
      <button type="button" class="annai-fallback__button" onClick={onClose}>
        {messages.close}
      </button>
    </div>
  );
}
