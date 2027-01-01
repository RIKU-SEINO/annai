import { messages } from "#/ui/messages.ts";

// PanelLauncherProps は、PanelLauncher の props を表す。
export type PanelLauncherProps = Readonly<{
  // onExpand は、開くボタンのクリックを受け取る。
  onExpand: () => void;
}>;

// PanelLauncher は、折りたたんだパネルの代わりに右下に表示する、パネルを開くボタンを返す。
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
