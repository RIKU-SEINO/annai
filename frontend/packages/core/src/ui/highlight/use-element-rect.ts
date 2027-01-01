import { useEffect, useState } from "preact/hooks";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";

// useElementRect は、要素のインデックス target の要素の位置を返し、スクロールやリサイズのたびに再取得する。
export function useElementRect(locator: TargetLocator, target: number): Rect | undefined {
  const [rect, setRect] = useState(() => locator.rectOf(target));
  useEffect(() => {
    let frame = 0;
    // update は、次の描画の前に、要素の位置を再取得する。
    const update = (): void => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => setRect(locator.rectOf(target)));
    };
    update();
    window.addEventListener("scroll", update, { capture: true, passive: true });
    window.addEventListener("resize", update);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", update, { capture: true });
      window.removeEventListener("resize", update);
    };
  }, [locator, target]);
  return rect;
}
