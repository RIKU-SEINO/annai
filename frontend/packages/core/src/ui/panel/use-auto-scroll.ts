import type { RefObject } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";

// stickThresholdPx は、末尾までの残りがこれより短ければ、末尾までスクロールしているとみなす長さを表す。
const stickThresholdPx = 24;

// useAutoScroll は、change が変わるたびに、利用者が上にスクロールしていなければ、list を末尾までスクロールする。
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
