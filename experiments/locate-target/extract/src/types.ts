/** 画面の読み取り方 */
export const READER_NAMES = ['page-agent', 'ax'] as const
export type ReaderName = (typeof READER_NAMES)[number]

/** 評価の問題。cases/*.json の1件 */
export type ActionType = 'click' | 'input' | 'explain'

export type Case = {
  id: string
  /** pages/ からの相対パス */
  page: string
  goal: string
  expect: {
    type: ActionType
    /** 正解の要素。複数の要素に当たってもよく、どれを指しても正解とする */
    selectors: string[]
  }
  /** 問題を直したときの理由など */
  note?: string
  /** 採点から外す理由。あれば extract で飛ばす（--all のときは含める） */
  exclude?: string
}

/** LLMに渡す画面。設計の page と同じ形 */
export type PageSnapshot = {
  title: string
  content: string
}

/** ブラウザの中で読み取った結果 */
export type BrowserResult = {
  page: PageSnapshot
  /** 正解のセレクタに当たった要素の、その回の番号 */
  answerIndices: number[]
  /** 番号の付いた要素に1つも当たらなかったセレクタ */
  unmatchedSelectors: string[]
}

/** extract が書き出し、run が読む1件 */
export type ExtractedCase = {
  id: string
  goal: string
  page: PageSnapshot
  expect: {
    type: ActionType
    indices: number[]
  }
}

export type ExtractedFile = {
  reader: ReaderName
  generatedAt: string
  cases: ExtractedCase[]
}

/** 問題を作るときに使う。番号ごとに、その要素を指すCSSセレクタを付ける */
export type InspectResult = {
  page: PageSnapshot
  selectors: Record<number, string>
}

declare global {
  interface Window {
    annaiExtract: (reader: ReaderName, answerSelectors: string[]) => Promise<BrowserResult>
    annaiInspect: (reader: ReaderName) => Promise<InspectResult>
  }
}
