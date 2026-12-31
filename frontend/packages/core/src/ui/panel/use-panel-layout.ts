import { useEffect, useState } from "preact/hooks";
import type { LayoutController, PanelLayout } from "#/model/panel-layout.ts";

// usePanelLayout は、layout のパネルの状態を返し、変わったら描き直す。
export function usePanelLayout(layout: LayoutController): PanelLayout {
  const [state, setState] = useState(() => layout.getState());
  useEffect(() => {
    setState(layout.getState());
    return layout.subscribe(() => setState(layout.getState()));
  }, [layout]);
  return state;
}
