import { useEffect, useState } from "preact/hooks";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";
import type { Cursor } from "#/model/run-state.ts";
import highlightCss from "#/ui/highlight/highlight.css?inline";
import { messages } from "#/ui/messages.ts";

// AnnaiCursorProps は、AnnaiCursor の props を表す。
export type AnnaiCursorProps = Readonly<{ locator: TargetLocator; cursor: Cursor | undefined }>;

// Point は、表示領域の左上からの px で表した位置を表す。
type Point = Readonly<{ left: number; top: number }>;

// AnnaiCursor は、「annai」と添えた annai のカーソルを、cursor の要素の中央に返す。
// 画面を読み取り直すと要素のインデックスが変わるため、位置は cursor.seq が変わったときのみ取得する。
export function AnnaiCursor({ locator, cursor }: AnnaiCursorProps) {
  const [point, setPoint] = useState<Point | undefined>(undefined);
  useEffect(() => {
    if (cursor === undefined) {
      setPoint(undefined);
      return;
    }
    const rect = locator.rectOf(cursor.target);
    if (rect !== undefined) setPoint(centerOf(rect));
  }, [locator, cursor?.seq, cursor === undefined]);
  if (cursor === undefined || point === undefined) return null;
  return (
    <div class="annai-cursor" aria-hidden="true" style={{ left: `${point.left}px`, top: `${point.top}px` }}>
      <style>{highlightCss}</style>
      <CursorIcon />
      <span class="annai-cursor__label">{messages.cursor}</span>
    </div>
  );
}

// centerOf は、rect の中央の位置を返す。
function centerOf(rect: Rect): Point {
  return { left: rect.left + rect.width / 2, top: rect.top + rect.height / 2 };
}

// CursorIcon は、annai のカーソルの矢印のアイコンを返す。
function CursorIcon() {
  return (
    <svg viewBox="0 0 16 20" width="16" height="20" aria-hidden="true" focusable="false">
      <path
        d="M1 1v15l4-4 3 7 3-1.5-3-6.5h6z"
        fill="var(--annai-accent)"
        stroke="var(--annai-surface)"
        stroke-width="1.5"
        stroke-linejoin="round"
      />
    </svg>
  );
}
