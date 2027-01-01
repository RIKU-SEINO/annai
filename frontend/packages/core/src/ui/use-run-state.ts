import { useEffect, useState } from "preact/hooks";
import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";

// useRunState は、controller の Run の状態を返し、状態が変わったら再描画する。
export function useRunState(controller: RunController): RunState {
  const [state, setState] = useState(() => controller.getState());
  useEffect(() => {
    setState(controller.getState());
    return controller.subscribe(() => setState(controller.getState()));
  }, [controller]);
  return state;
}
