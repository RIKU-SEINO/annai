import type { TargetLocator } from "#/model/page-reader.ts";
import type { LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import { Highlight } from "#/ui/highlight/highlight.tsx";
import { Panel } from "#/ui/panel/panel.tsx";
import { useRunState } from "#/ui/use-run-state.ts";

// RunViewProps は、RunView の props を表す。
export type RunViewProps = Readonly<{ controller: RunController; layout: LayoutController; locator: TargetLocator }>;

// RunView は、Run の状態に応じたパネルとハイライトを返す。
export function RunView({ controller, layout, locator }: RunViewProps) {
  const state = useRunState(controller);
  const action = state.phase === "showing" ? state.action : undefined;
  return (
    <>
      {action?.target !== undefined && <Highlight locator={locator} target={action.target} label={action.label} />}
      <Panel state={state} controller={controller} layout={layout} />
    </>
  );
}
