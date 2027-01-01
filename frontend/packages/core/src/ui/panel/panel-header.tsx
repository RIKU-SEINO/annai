import { messages } from "#/ui/messages.ts";
import type { DragHandleProps } from "#/ui/panel/use-pointer-drag.ts";

// PanelHeaderProps は、PanelHeader の props を表す。
export type PanelHeaderProps = Readonly<{
  // moveProps は、ドラッグでパネルを移動するイベントハンドラーを表す。
  moveProps: DragHandleProps;
  // onCollapse は、折りたたむボタンのクリックを受け取る。
  onCollapse: () => void;
}>;

// PanelHeader は、ドラッグでパネルを移動できるヘッダーと、パネルを折りたたむボタンを返す。
export function PanelHeader({ moveProps, onCollapse }: PanelHeaderProps) {
  return (
    <header class="annai-panel__header" title={messages.dragHandle} {...moveProps}>
      <span class="annai-panel__grip" aria-hidden="true" />
      <span class="annai-panel__title">{messages.title}</span>
      <button
        type="button"
        class="annai-panel__icon-button"
        aria-label={messages.collapse}
        title={messages.collapse}
        onClick={onCollapse}
      >
        <span class="annai-panel__minimize" aria-hidden="true" />
      </button>
    </header>
  );
}
