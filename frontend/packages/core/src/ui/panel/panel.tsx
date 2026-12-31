import { useRef } from "preact/hooks";
import type { LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { messages } from "#/ui/messages.ts";
import chatCss from "#/ui/panel/chat.css?inline";
import { ChatTimeline } from "#/ui/panel/chat-timeline.tsx";
import { Composer } from "#/ui/panel/composer.tsx";
import panelCss from "#/ui/panel/panel.css?inline";
import { PanelHeader } from "#/ui/panel/panel-header.tsx";
import { PanelLauncher } from "#/ui/panel/panel-launcher.tsx";
import { usePanelFrame } from "#/ui/panel/use-panel-frame.ts";
import { usePanelLayout } from "#/ui/panel/use-panel-layout.ts";

// PanelProps は、Panel に渡すものを表す。
export type PanelProps = Readonly<{ state: RunState; controller: RunController; layout: LayoutController }>;

// Panel は、動かせて大きさを変えられる枠の中に、やりとりのタイムラインと入力欄を出すパネルを返す。
// 畳んでいる間は、書きかけの文を残すため、パネルを消さずに隠し、開くボタンを出す。
export function Panel({ state, controller, layout }: PanelProps) {
  const current = usePanelLayout(layout);
  const panel = useRef<HTMLElement>(null);
  const { style, moveProps, resizeProps } = usePanelFrame(layout, current, panel);
  return (
    <>
      <style>{panelCss}</style>
      <style>{chatCss}</style>
      <section ref={panel} class="annai-panel" aria-label={messages.title} hidden={current.collapsed} style={style}>
        <div class="annai-panel__resize" title={messages.resizeHandle} aria-hidden="true" {...resizeProps} />
        <PanelHeader moveProps={moveProps} onCollapse={() => layout.setCollapsed(true)} />
        <ChatTimeline state={state} controller={controller} />
        <Composer state={state} controller={controller} />
      </section>
      {current.collapsed && <PanelLauncher onExpand={() => layout.setCollapsed(false)} />}
    </>
  );
}
