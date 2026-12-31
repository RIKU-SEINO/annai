import { messages } from "#/ui/messages.ts";
import type { DragHandleProps } from "#/ui/panel/use-pointer-drag.ts";

// PanelHeaderProps は、PanelHeader に渡すものを表す。
export type PanelHeaderProps = Readonly<{
  // moveProps は、つかんでパネルを動かすイベントを表す。
  moveProps: DragHandleProps;
  // onCollapse は、畳むボタンが押されたことを受け取る。
  onCollapse: () => void;
}>;

// PanelHeader は、つかんでパネルを動かせる見出しと、パネルを畳むボタンを返す。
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
