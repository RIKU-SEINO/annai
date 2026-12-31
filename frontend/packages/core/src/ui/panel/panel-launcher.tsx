import { messages } from "#/ui/messages.ts";

// PanelLauncherProps は、PanelLauncher に渡すものを表す。
export type PanelLauncherProps = Readonly<{
  // onExpand は、開くボタンが押されたことを受け取る。
  onExpand: () => void;
}>;

// PanelLauncher は、畳んだパネルの代わりに右下に出す、パネルを開くボタンを返す。
export function PanelLauncher({ onExpand }: PanelLauncherProps) {
  return (
    <button
      type="button"
      class="annai-launcher"
      aria-label={messages.expand}
      title={messages.expand}
      onClick={onExpand}
    >
      {messages.title}
    </button>
  );
}
