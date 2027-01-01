import { targetsOf } from "#/model/action.ts";
import type { TargetLocator } from "#/model/page-reader.ts";
import type { LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import { AnnaiCursor } from "#/ui/highlight/annai-cursor.tsx";
import { Highlight } from "#/ui/highlight/highlight.tsx";
import { Panel } from "#/ui/panel/panel.tsx";
import { useRunState } from "#/ui/use-run-state.ts";

// RunViewProps は、RunView の props を表す。
export type RunViewProps = Readonly<{ controller: RunController; layout: LayoutController; locator: TargetLocator }>;

// RunView は、Run の状態に応じたパネル、依頼の枠、annai のカーソルを返す。
export function RunView({ controller, layout, locator }: RunViewProps) {
  const state = useRunState(controller);
  const targets = state.phase === "showing" ? targetsOf(state.action) : [];
  return (
    <>
      {targets.length > 0 && <Highlight locator={locator} targets={targets} />}
      <AnnaiCursor locator={locator} cursor={state.phase === "idle" ? undefined : state.cursor} />
      <Panel state={state} controller={controller} layout={layout} />
    </>
  );
}
