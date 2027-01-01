import { useEffect, useState } from "preact/hooks";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";

// clusterGap は、1つの枠にまとめる要素同士の間隔の上限を px で表す。
export const clusterGap = 24;

// useTargetRects は、要素のインデックス targets の要素を、近いものどうしでまとめた範囲を返し、スクロールやリサイズのたびに再取得する。
export function useTargetRects(locator: TargetLocator, targets: readonly number[]): readonly Rect[] {
  const key = targets.join(",");
  const [rects, setRects] = useState(() => clustersOf(locator, targets));
  useEffect(() => {
    let frame = 0;
    // update は、次の描画の前に、要素の位置を再取得する。
    const update = (): void => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => setRects(clustersOf(locator, targets)));
    };
    update();
    window.addEventListener("scroll", update, { capture: true, passive: true });
    window.addEventListener("resize", update);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", update, { capture: true });
      window.removeEventListener("resize", update);
    };
  }, [locator, key]);
  return rects;
}

// clustersOf は、要素のインデックス targets の要素のうち、画面にあるものを、近いものどうしでまとめた範囲を返す。
function clustersOf(locator: TargetLocator, targets: readonly number[]): readonly Rect[] {
  return clusterRects(targets.map((target) => locator.rectOf(target)).filter((rect) => rect !== undefined));
}

// clusterRects は、rects のうち、間隔が clusterGap 以下のものどうしを1つの範囲にまとめたリストを返す。
export function clusterRects(rects: readonly Rect[]): readonly Rect[] {
  const clusters: Rect[] = [];
  for (const rect of rects) {
    let merged = rect;
    for (let index = clusters.length - 1; index >= 0; index--) {
      const cluster = clusters[index];
      if (cluster !== undefined && isNear(cluster, merged)) {
        merged = union(cluster, merged);
        clusters.splice(index, 1);
        index = clusters.length;
      }
    }
    clusters.push(merged);
  }
  return clusters;
}

// isNear は、a と b の間隔が、縦と横のどちらも clusterGap 以下であるかを返す。
function isNear(a: Rect, b: Rect): boolean {
  const horizontal = Math.max(a.left, b.left) - Math.min(a.left + a.width, b.left + b.width);
  const vertical = Math.max(a.top, b.top) - Math.min(a.top + a.height, b.top + b.height);
  return horizontal <= clusterGap && vertical <= clusterGap;
}

// union は、a と b をすべて含む範囲を返す。
function union(a: Rect, b: Rect): Rect {
  const left = Math.min(a.left, b.left);
  const top = Math.min(a.top, b.top);
  const right = Math.max(a.left + a.width, b.left + b.width);
  const bottom = Math.max(a.top + a.height, b.top + b.height);
  return { left, top, width: right - left, height: bottom - top };
}
