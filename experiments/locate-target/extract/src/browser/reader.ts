import type { PageSnapshot } from '../types'

/** 画面の読み取り方。番号と要素の対応も返す */
export type ReadResult = {
  page: PageSnapshot
  elements: Map<number, Element>
}

export type Reader = () => Promise<ReadResult>
