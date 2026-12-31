import type { RefObject } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";

// stickThresholdPx は、最後までの残りがこれより短ければ、最後まで見ているとみなす長さを表す。
const stickThresholdPx = 24;

// useAutoScroll は、change が変わるたびに、利用者が上に戻していなければ、list を最後まで送る。
// 返す関数は、list の scroll イベントに付ける。
export function useAutoScroll(list: RefObject<HTMLElement | null>, change: unknown): () => void {
  const atEnd = useRef(true);
  useLayoutEffect(() => {
    const element = list.current;
    if (element !== null && atEnd.current) element.scrollTop = element.scrollHeight;
  }, [list, change]);
  return () => {
    const element = list.current;
    if (element === null) return;
    atEnd.current = element.scrollHeight - element.scrollTop - element.clientHeight < stickThresholdPx;
  };
}
