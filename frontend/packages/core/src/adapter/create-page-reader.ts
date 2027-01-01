import type { ElementIndex } from "#/adapter/element-index.ts";
import { createPageAgentReader } from "#/adapter/page-agent/page-agent-reader.ts";
import type { PageReader } from "#/model/page-reader.ts";

// PageReaderKind は、PageReader の実装の種類を表す。
export type PageReaderKind = "page-agent";

// PageReaderDeps は、どの PageReader の実装にも渡す依存を表す。
export type PageReaderDeps = Readonly<{
  // document は、読み取る画面を表す。
  document: Document;
  // elements は、読み取るたびに要素のインデックスと要素の対応を書き込む先を表す。
  elements: ElementIndex;
  // ownRoot は、読み取りから除く annai 自身の UI の要素を表す。
  ownRoot: Element;
}>;

// createPageReader は、kind の実装の PageReader を生成する。
export function createPageReader(kind: PageReaderKind, deps: PageReaderDeps): PageReader {
  switch (kind) {
    case "page-agent":
      return createPageAgentReader(deps);
    default: {
      const unhandled: never = kind;
      return unhandled;
    }
  }
}
