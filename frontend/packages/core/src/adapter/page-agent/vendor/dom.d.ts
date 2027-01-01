// dom.d.ts は、vendor に取り込んだ page-agent の dom.js のうち、annai が使う部分の型を表す。

// DomConfig は、画面の読み取りの設定を表す。
export interface DomConfig {
  viewportExpansion?: number;
  interactiveBlacklist?: Element[];
  interactiveWhitelist?: Element[];
  includeAttributes?: string[];
  highlightOpacity?: number;
  highlightLabelOpacity?: number;
  keepSemanticTags?: boolean;
}

// TextDomNode は、読み取ったテキストノードを表す。
export interface TextDomNode {
  readonly type: "TEXT_NODE";
  readonly text: string;
  readonly isVisible: boolean;
}

// ElementDomNode は、読み取った要素のノードを表す。
export interface ElementDomNode {
  readonly type?: undefined;
  readonly tagName: string;
  readonly attributes?: Readonly<Record<string, string>>;
  readonly children?: readonly string[];
  readonly isInteractive?: boolean;
  readonly highlightIndex?: number;
  readonly ref?: HTMLElement;
}

// FlatDomTree は、読み取った画面を、ID からノードを引ける形で表す。
export interface FlatDomTree {
  readonly rootId: string;
  readonly map: Readonly<Record<string, TextDomNode | ElementDomNode>>;
}

// InteractiveElementDomNode は、インデックスを割り当てた要素のノードを表す。
export interface InteractiveElementDomNode extends ElementDomNode {
  readonly isInteractive: true;
  readonly highlightIndex: number;
  readonly ref: HTMLElement;
}

export function getFlatTree(config: DomConfig): FlatDomTree;
export function flatTreeToString(
  flatTree: FlatDomTree,
  includeAttributes?: string[],
  keepSemanticTags?: boolean,
): string;
export function getSelectorMap(flatTree: FlatDomTree): Map<number, InteractiveElementDomNode>;
export function cleanUpHighlights(): void;
