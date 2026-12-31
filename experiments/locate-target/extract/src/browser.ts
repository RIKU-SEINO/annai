// ブラウザの中で動く。esbuild で1ファイルにまとめ、ページに差し込む
import { PageController } from '@page-agent/page-controller'
import type { BrowserResult, InspectResult } from './types'

const BUTTON_INPUT_TYPES = new Set(['submit', 'button', 'reset', 'image'])

/**
 * 入力欄の値と編集中の文章を消す。
 * 見本のページを読み取るための、実験だけの方法。利用者のページでは入力を壊すので使えない
 */
function removeUserText(): void {
  for (const input of document.querySelectorAll('input')) {
    if (BUTTON_INPUT_TYPES.has(input.type)) continue
    input.removeAttribute('value')
    input.value = ''
  }
  for (const textarea of document.querySelectorAll('textarea')) {
    textarea.textContent = ''
    textarea.value = ''
  }
  for (const editable of document.querySelectorAll('[contenteditable]')) {
    if (editable.getAttribute('contenteditable') === 'false') continue
    editable.textContent = ''
  }
}

/** page-agent の private な selectorMap を読む。公開の方法がないため（docs/page-agent-notes.md） */
type IndexedElement = { ref: HTMLElement }
function readSelectorMap(controller: PageController): Map<number, IndexedElement> {
  const holder = controller as unknown as { selectorMap?: unknown }
  if (!(holder.selectorMap instanceof Map)) {
    throw new Error('page-agent の selectorMap が見つからない。版が変わった可能性がある')
  }
  return holder.selectorMap as Map<number, IndexedElement>
}

function findIndices(map: Map<number, IndexedElement>, selector: string): number[] {
  const targets = [...document.querySelectorAll(selector)]
  const indices: number[] = []
  for (const [index, { ref }] of map) {
    if (targets.some((target) => target === ref || target.contains(ref))) indices.push(index)
  }
  return indices
}

window.annaiExtract = async (answerSelectors: string[]): Promise<BrowserResult> => {
  removeUserText()
  const controller = new PageController({ viewportExpansion: -1 })
  const state = await controller.getBrowserState()
  await controller.cleanUpHighlights()

  const map = readSelectorMap(controller)
  const answerIndices = new Set<number>()
  const unmatchedSelectors: string[] = []
  for (const selector of answerSelectors) {
    const found = findIndices(map, selector)
    if (found.length === 0) unmatchedSelectors.push(selector)
    for (const index of found) answerIndices.add(index)
  }

  return {
    // URL を含む header は送らない（未決事項）
    page: { title: state.title, content: state.content },
    answerIndices: [...answerIndices].sort((a, b) => a - b),
    unmatchedSelectors,
  }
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

window.annaiInspect = async (): Promise<InspectResult> => {
  removeUserText()
  const controller = new PageController({ viewportExpansion: -1 })
  const state = await controller.getBrowserState()
  await controller.cleanUpHighlights()
  const selectors: Record<number, string> = {}
  for (const [index, { ref }] of readSelectorMap(controller)) selectors[index] = selectorOf(ref)
  return { page: { title: state.title, content: state.content }, selectors }
}
