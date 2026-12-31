// ブラウザの中で動く。esbuild で1ファイルにまとめ、ページに入れる
import type { BrowserResult, InspectResult, ReaderName } from '../types'
import { readWithAccessibilityTree } from './axReader'
import { readWithPageAgent } from './pageAgentReader'
import type { Reader } from './reader'

const READERS: Record<ReaderName, Reader> = {
  'page-agent': readWithPageAgent,
  ax: readWithAccessibilityTree,
}

function findIndices(elements: Map<number, Element>, selector: string): number[] {
  const targets = [...document.querySelectorAll(selector)]
  const indices: number[] = []
  for (const [index, element] of elements) {
    if (targets.some((target) => target === element || target.contains(element))) indices.push(index)
  }
  return indices
}

window.annaiExtract = async (reader: ReaderName, answerSelectors: string[]): Promise<BrowserResult> => {
  const { page, elements } = await READERS[reader]()
  const answerIndices = new Set<number>()
  const unmatchedSelectors: string[] = []
  for (const selector of answerSelectors) {
    const found = findIndices(elements, selector)
    if (found.length === 0) unmatchedSelectors.push(selector)
    for (const index of found) answerIndices.add(index)
  }
  return { page, answerIndices: [...answerIndices].sort((a, b) => a - b), unmatchedSelectors }
}

/** 要素を一意に指すCSSセレクタを作る。idがあればそれを使い、なければ nth-of-type でたどる */
function selectorOf(element: Element): string {
  const parts: string[] = []
  let current: Element | null = element
  while (current !== null && current !== document.documentElement) {
    if (current.id !== '' && document.querySelectorAll(`#${CSS.escape(current.id)}`).length === 1) {
      parts.unshift(`#${CSS.escape(current.id)}`)
      break
    }
    const tag = current.tagName.toLowerCase()
    const parent: Element | null = current.parentElement
    const sameTag = parent === null ? [] : [...parent.children].filter((child) => child.tagName === current?.tagName)
    parts.unshift(sameTag.length > 1 ? `${tag}:nth-of-type(${sameTag.indexOf(current) + 1})` : tag)
    current = parent
  }
  return parts.join(' > ')
}

window.annaiInspect = async (reader: ReaderName): Promise<InspectResult> => {
  const { page, elements } = await READERS[reader]()
  const selectors: Record<number, string> = {}
  for (const [index, element] of elements) selectors[index] = selectorOf(element)
  return { page, selectors }
}
