import type { HTMLAttributes } from "preact";
import { useRef } from "preact/hooks";

// DragDelta は、つかみ始めてからポインターが動いた量（px）を表す。
export type DragDelta = Readonly<{ dx: number; dy: number }>;

// DragHandlers は、つかむ操作の始まり、動き、終わりを受け取る関数を表す。
export type DragHandlers = Readonly<{
  // onStart は、つかみ始めたことを受け取る。
  onStart: () => void;
  // onMove は、つかんだまま動いた量を受け取る。
  onMove: (delta: DragDelta) => void;
  // onEnd は、つかむのをやめたことを受け取る。
  onEnd: () => void;
}>;

// DragHandleProps は、つかむ部分に付けるイベントを表す。
export type DragHandleProps = Pick<
  HTMLAttributes<HTMLElement>,
  "onPointerDown" | "onPointerMove" | "onPointerUp" | "onPointerCancel"
>;

// usePointerDrag は、つかむ部分に付けると handlers を呼ぶイベントを返す。
// つかむ部分の中のボタンを押したときは、つかんだことにしない。
export function usePointerDrag(handlers: DragHandlers): DragHandleProps {
  const origin = useRef<Readonly<{ x: number; y: number }> | undefined>(undefined);
  // end は、つかんでいればやめる。
  const end = (): void => {
    if (origin.current === undefined) return;
    origin.current = undefined;
    handlers.onEnd();
  };
  return {
    onPointerDown: (event) => {
      if (event.button !== 0) return;
      if (event.target instanceof Element && event.target.closest("button") !== null) return;
      event.preventDefault();
      origin.current = { x: event.clientX, y: event.clientY };
      event.currentTarget.setPointerCapture?.(event.pointerId);
      handlers.onStart();
    },
    onPointerMove: (event) => {
      const start = origin.current;
      if (start === undefined) return;
      handlers.onMove({ dx: event.clientX - start.x, dy: event.clientY - start.y });
    },
    onPointerUp: end,
    onPointerCancel: end,
  };
}
