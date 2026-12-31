import { PageController } from '@page-agent/page-controller'
import type { ReadResult } from './reader'

const BUTTON_INPUT_TYPES = new Set(['submit', 'button', 'reset', 'image'])

/**
 * 入力欄の値と編集中の文章を消す。page-agent は値を外す設定がないため。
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
function readSelectorMap(controller: PageController): Map<number, { ref: HTMLElement }> {
  const holder = controller as unknown as { selectorMap?: unknown }
  if (!(holder.selectorMap instanceof Map)) {
    throw new Error('page-agent の selectorMap が見つからない。版が変わった可能性がある')
  }
  return holder.selectorMap as Map<number, { ref: HTMLElement }>
}

export async function readWithPageAgent(): Promise<ReadResult> {
  removeUserText()
  const controller = new PageController({ viewportExpansion: -1 })
  const state = await controller.getBrowserState()
  await controller.cleanUpHighlights()
  const elements = new Map<number, Element>()
  for (const [index, { ref }] of readSelectorMap(controller)) elements.set(index, ref)
  // URL を含む header は送らない（未決事項）
  return { page: { title: state.title, content: state.content }, elements }
}
