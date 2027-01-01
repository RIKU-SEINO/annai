import type { Rect, TargetLocator } from "#/model/page-reader.ts";

// ElementIndex は、最後に読み取った画面の、要素のインデックスと要素の対応を表す。
// PageReader の実装は、読み取るたびに replace でこの対応を置き換える。
export class ElementIndex implements TargetLocator {
  #elements: ReadonlyMap<number, Element> = new Map();

  // replace は、対応を elements に置き換える。
  replace(elements: ReadonlyMap<number, Element>): void {
    this.#elements = elements;
  }

  // elementOf は、要素のインデックス target の要素を返す。DOM から削除された要素は返さない。
  elementOf(target: number): Element | undefined {
    const element = this.#elements.get(target);
    return element?.isConnected ? element : undefined;
  }

  // rectOf は、要素のインデックス target の要素の位置を返す。
  rectOf(target: number): Rect | undefined {
    const rect = this.elementOf(target)?.getBoundingClientRect();
    return rect === undefined ? undefined : { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
  }
}
