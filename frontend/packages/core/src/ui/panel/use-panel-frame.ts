import type { RefObject } from "preact";
import { useRef, useState } from "preact/hooks";
import {
  clampPosition,
  clampSize,
  type LayoutController,
  type PanelFrame,
  type PanelLayout,
  type PanelSize,
  sizeLimits,
  type Viewport,
} from "#/model/panel-layout.ts";
import { type DragHandleProps, usePointerDrag } from "#/ui/panel/use-pointer-drag.ts";

// fallbackEmPx は、文字の大きさを読めなかったときに使う 1em の px を表す。
const fallbackEmPx = 16;

// Measured は、つかみ始めたときのパネルの位置と大きさと、表示領域を表す。
type Measured = Readonly<{ frame: Required<PanelFrame>; viewport: Viewport; emPx: number }>;

// PanelFrameStyle は、パネルの要素に付ける位置と大きさを表す。
export type PanelFrameStyle = Readonly<Partial<Record<"right" | "bottom" | "width" | "height", string>>>;

// usePanelFrame は、パネルの位置と大きさの style と、動かす部分と大きさを変える部分に付けるイベントを返す。
// つかんでいる間はこの hook の中だけで位置を変え、放したときに layout に置く。
export function usePanelFrame(
  layout: LayoutController,
  current: PanelLayout,
  panel: RefObject<HTMLElement | null>,
): { style: PanelFrameStyle; moveProps: DragHandleProps; resizeProps: DragHandleProps } {
  const [draft, setDraft] = useState<PanelFrame | undefined>(undefined);
  const draftRef = useRef<PanelFrame | undefined>(undefined);
  const measured = useRef<Measured | undefined>(undefined);

  // change は、つかんでいる間の位置と大きさを next にする。
  const change = (next: PanelFrame | undefined): void => {
    draftRef.current = next;
    setDraft(next);
  };
  // start は、つかみ始めたときのパネルを測る。
  const start = (): void => {
    measured.current = measure(panel.current);
  };
  // commit は、つかんでいる間の位置と大きさを layout に置く。
  const commit = (): void => {
    const next = draftRef.current;
    measured.current = undefined;
    change(undefined);
    if (next !== undefined) layout.place(next);
  };

  const moveProps = usePointerDrag({
    onStart: start,
    onMove: ({ dx, dy }) => {
      const m = measured.current;
      if (m === undefined) return;
      const position = { right: m.frame.position.right - dx, bottom: m.frame.position.bottom - dy };
      change({ position: clampPosition(position, m.frame.size, m.viewport), ...sizePart(current.size) });
    },
    onEnd: commit,
  });
  const resizeProps = usePointerDrag({
    onStart: start,
    onMove: ({ dx, dy }) => {
      const m = measured.current;
      if (m === undefined) return;
      const size = { width: m.frame.size.width - dx, height: m.frame.size.height - dy };
      change({ position: m.frame.position, size: clampSize(size, sizeLimits(m.emPx, m.viewport)) });
    },
    onEnd: commit,
  });

  const frame = draft ?? current;
  return { style: toStyle(frame.position, frame.size), moveProps, resizeProps };
}

// measure は、パネルの要素 element の位置と大きさと表示領域を返す。要素がなければ返さない。
function measure(element: HTMLElement | null): Measured | undefined {
  const window = element?.ownerDocument.defaultView;
  if (element === null || window === null || window === undefined) return undefined;
  const rect = element.getBoundingClientRect();
  const viewport = { width: window.innerWidth, height: window.innerHeight };
  const emPx = Number.parseFloat(window.getComputedStyle(element).fontSize);
  return {
    frame: {
      position: { right: viewport.width - rect.right, bottom: viewport.height - rect.bottom },
      size: { width: rect.width, height: rect.height },
    },
    viewport,
    emPx: Number.isFinite(emPx) && emPx > 0 ? emPx : fallbackEmPx,
  };
}

// sizePart は、size があれば PanelFrame の size に入れるものを返す。
function sizePart(size: PanelSize | undefined): { size?: PanelSize } {
  return size === undefined ? {} : { size };
}

// toStyle は、position と size を、パネルの要素に付ける style にして返す。
function toStyle(position: PanelFrame["position"] | undefined, size: PanelSize | undefined): PanelFrameStyle {
  return {
    ...(position === undefined ? {} : { right: `${position.right}px`, bottom: `${position.bottom}px` }),
    ...(size === undefined ? {} : { width: `${size.width}px`, height: `${size.height}px` }),
  };
}
