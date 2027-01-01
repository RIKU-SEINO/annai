import type { HTMLAttributes } from "preact";
import { useRef } from "preact/hooks";

// DragDelta は、ドラッグを開始してからポインターが移動した量（px）を表す。
export type DragDelta = Readonly<{ dx: number; dy: number }>;

// DragHandlers は、ドラッグの開始、移動、終了を受け取る関数を表す。
export type DragHandlers = Readonly<{
  // onStart は、ドラッグの開始を受け取る。
  onStart: () => void;
  // onMove は、ドラッグ中の移動量を受け取る。
  onMove: (delta: DragDelta) => void;
  // onEnd は、ドラッグの終了を受け取る。
  onEnd: () => void;
}>;

// DragHandleProps は、ドラッグハンドルに付けるイベントハンドラーを表す。
export type DragHandleProps = Pick<
  HTMLAttributes<HTMLElement>,
  "onPointerDown" | "onPointerMove" | "onPointerUp" | "onPointerCancel"
>;

// usePointerDrag は、ドラッグハンドルに付けると handlers を呼ぶイベントハンドラーを返す。
// ドラッグハンドルの中のボタンをクリックしたときは、ドラッグを開始しない。
export function usePointerDrag(handlers: DragHandlers): DragHandleProps {
  const origin = useRef<Readonly<{ x: number; y: number }> | undefined>(undefined);
  // end は、ドラッグ中の場合はドラッグを終了する。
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
