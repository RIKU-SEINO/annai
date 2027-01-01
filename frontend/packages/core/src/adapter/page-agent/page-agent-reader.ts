import type { PageReaderDeps } from "#/adapter/create-page-reader.ts";
import { cleanUpHighlights, flatTreeToString, getFlatTree, getSelectorMap } from "#/adapter/page-agent/vendor/dom.js";
import type { PageReader } from "#/model/page-reader.ts";
import type { RawPage } from "#/model/sendable-page.ts";

// pageAgentFormat は、この PageReader の取得形式を表す。
const pageAgentFormat = "page-agent/1";

// ignoreAttribute は、page-agent が読み取りの対象から除外する要素の属性を表す。
const ignoreAttribute = "data-page-agent-ignore";

// createPageAgentReader は、page-agent の DOM の処理で画面を読み取る PageReader を生成する。
export function createPageAgentReader(options: PageReaderDeps): PageReader {
  options.ownRoot.setAttribute(ignoreAttribute, "true");
  return {
    read: async (): Promise<RawPage> => {
      const tree = getFlatTree({ viewportExpansion: -1 });
      cleanUpHighlights();
      const elements = new Map<number, Element>();
      for (const [index, node] of getSelectorMap(tree)) elements.set(index, node.ref);
      options.elements.replace(elements);
      return {
        url: options.document.location.href,
        title: options.document.title,
        format: pageAgentFormat,
        content: flatTreeToString(tree),
      };
    },
  };
}
