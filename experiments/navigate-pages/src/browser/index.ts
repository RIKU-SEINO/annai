// ページの中で動かす部分。page-agent で画面を読み取り、番号の要素を操作する
import { PageController } from '@page-agent/page-controller'
import type { PageSnapshot } from '../types'

declare global {
  interface Window {
    annaiRead(): Promise<PageSnapshot>
    annaiClick(index: number): boolean
    annaiInput(index: number, value: string): boolean
  }
}

/** 最後に読み取ったときの、番号と要素の対応 */
let elements = new Map<number, HTMLElement>()

/** page-agent の private な selectorMap を読む。公開の方法がないため（docs/page-agent-notes.md） */
function readSelectorMap(controller: PageController): Map<number, { ref: HTMLElement }> {
  const holder = controller as unknown as { selectorMap?: unknown }
  if (!(holder.selectorMap instanceof Map)) {
    throw new Error('page-agent の selectorMap が見つからない。版が変わった可能性がある')
  }
  return holder.selectorMap as Map<number, { ref: HTMLElement }>
}

window.annaiRead = async () => {
  const controller = new PageController({ viewportExpansion: -1 })
  const state = await controller.getBrowserState()
  await controller.cleanUpHighlights()
  elements = new Map([...readSelectorMap(controller)].map(([index, { ref }]) => [index, ref]))
  return { title: state.title, content: state.content }
}

window.annaiClick = (index) => {
  const element = elements.get(index)
  if (element === undefined) return false
  element.click()
  return true
}

window.annaiInput = (index, value) => {
  const element = elements.get(index)
  if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    element.focus()
    element.value = value
  } else if (element instanceof HTMLSelectElement) {
    const option = [...element.options].find((item) => item.label === value || item.value === value)
    if (option === undefined) return false
    element.value = option.value
  } else {
    return false
  }
  element.dispatchEvent(new Event('input', { bubbles: true }))
  element.dispatchEvent(new Event('change', { bubbles: true }))
  return true
}
