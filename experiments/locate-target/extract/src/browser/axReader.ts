// アクセシビリティツリーに沿って画面を文字列にする読み取り方。
// 役割と名前はアクセシビリティの仕様どおりに計算し、表は行と列を残す。
// 入力欄の値と編集中の文章は、最初から出力に含めない。
// 押せない要素（大きさが0、ほかの要素に隠れている、モーダルの裏にある）には番号を振らない
import { computeAccessibleName, getRole, isDisabled } from 'dom-accessibility-api'
import type { ReadResult } from './reader'

/** 押したり入力したりできる役割。名前で中身を表すので、子は読まない */
const INTERACTIVE_ROLES = new Set([
  'link',
  'button',
  'textbox',
  'searchbox',
  'combobox',
  'listbox',
  'checkbox',
  'radio',
  'switch',
  'tab',
  'menuitem',
  'menuitemcheckbox',
  'menuitemradio',
  'option',
  'slider',
  'spinbutton',
  'treeitem',
])

/** 区画を表す役割。見出しのように出力し、中を字下げする */
const LANDMARK_ROLES = new Set([
  'banner',
  'navigation',
  'main',
  'contentinfo',
  'complementary',
  'search',
  'dialog',
  'alertdialog',
])

const SKIPPED_TAGS = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'HEAD', 'META', 'LINK'])

/** 中に押せる要素があるかを調べるセレクタ。推定で押せるとした要素の扱いに使う */
const INTERACTIVE_DESCENDANT =
  'a, button, input, select, textarea, summary, [role="button"], [role="link"], [tabindex], [onclick], [contenteditable]'

/** 押せる要素によく付く class。ライブラリの慣習から */
const CLICKABLE_CLASSES = ['button', 'btn', 'dropdown-toggle']

/** 隠れているかを調べるときに、要素の角から内側へずらす幅（px） */
const PROBE_MARGIN = 5

const MAX_NAME_LENGTH = 100
const MAX_OPTIONS = 40

type Context = {
  lines: string[]
  elements: Map<number, Element>
  /** 画面全体を覆う層（開いたままのお知らせの背景など）。なければ undefined */
  blockingLayer: Element | undefined
}

function normalize(text: string): string {
  return text.replace(/\s+/g, ' ').trim()
}

function truncate(text: string, max = MAX_NAME_LENGTH): string {
  return text.length > max ? `${text.slice(0, max)}…` : text
}

/** display:none や aria-hidden などで、要素ごと出さないものか */
function isExcludedSubtree(element: Element): boolean {
  if (SKIPPED_TAGS.has(element.tagName)) return true
  if (element.getAttribute('aria-hidden') === 'true') return true
  if (element instanceof HTMLElement && (element.hidden || element.inert)) return true
  // display:none と content-visibility:hidden を除く。中身が描かれない
  return !element.checkVisibility()
}

/** visibility:hidden の要素。子は visible に戻せるので、子は読む */
function isInvisibleItself(element: Element): boolean {
  return getComputedStyle(element).visibility !== 'visible'
}

function hasPointerCursor(element: Element): boolean {
  if (getComputedStyle(element).cursor !== 'pointer') return false
  const parent = element.parentElement
  // cursor は子に継承されるので、親から受け継いだだけのものは数えない
  return parent === null || getComputedStyle(parent).cursor !== 'pointer'
}

/**
 * 役割はないが、押せると推定できる要素か。
 * クリックの処理だけを付けた div や、href のない a を拾うため。
 * addEventListener で付けた処理は外から調べられないので、属性、class、カーソルの形から推定する
 */
function looksClickable(element: Element): boolean {
  if (!(element instanceof HTMLElement)) return false
  if (element.querySelector(INTERACTIVE_DESCENDANT) !== null) return false
  const popup = element.getAttribute('aria-haspopup')
  return (
    element.tagName === 'A' ||
    element.hasAttribute('onclick') ||
    typeof element.onclick === 'function' ||
    element.hasAttribute('onmousedown') ||
    element.hasAttribute('tabindex') ||
    element.hasAttribute('data-toggle') ||
    element.hasAttribute('data-bs-toggle') ||
    (popup !== null && popup !== 'false') ||
    CLICKABLE_CLASSES.some((name) => element.classList.contains(name)) ||
    hasPointerCursor(element)
  )
}

/** 編集できる範囲の外側の要素か。中は利用者が書いた文章なので、入力欄として扱い中を読まない */
function isEditableRoot(element: Element): boolean {
  if (!(element instanceof HTMLElement) || !element.isContentEditable) return false
  const parent = element.parentElement
  return parent === null || !parent.isContentEditable
}

function roleOf(element: Element): string {
  const role = getRole(element)
  if (role !== null) return role
  return isEditableRoot(element) ? 'textbox' : ''
}

/** 大きさのある矩形。なければ、画面に描かれていない */
function visibleRect(element: Element): DOMRect | undefined {
  return [...element.getClientRects()].find((rect) => rect.width > 0 && rect.height > 0)
}

/** a が b を含むか。Shadow DOM の境界をまたいで調べる */
function containsComposed(a: Element, b: Element): boolean {
  let current: Node | null = b
  while (current !== null) {
    if (current === a) return true
    current = current instanceof ShadowRoot ? current.host : current.parentNode
  }
  return false
}

/**
 * 画面全体を覆う層を探す。画面の四隅が、どれも同じ position:fixed の要素に当たり、
 * それが画面のほぼ全体を覆っていれば、その要素を返す
 */
function findBlockingLayer(): Element | undefined {
  const width = window.innerWidth
  const height = window.innerHeight
  const corners = [
    { x: PROBE_MARGIN, y: PROBE_MARGIN },
    { x: width - PROBE_MARGIN, y: PROBE_MARGIN },
    { x: PROBE_MARGIN, y: height - PROBE_MARGIN },
    { x: width - PROBE_MARGIN, y: height - PROBE_MARGIN },
  ]
  const layers = corners.map(({ x, y }) => fixedCoveringAncestor(document.elementFromPoint(x, y), width, height))
  const first = layers[0]
  return first !== undefined && layers.every((layer) => layer === first) ? first : undefined
}

function fixedCoveringAncestor(element: Element | null, width: number, height: number): Element | undefined {
  for (let current = element; current !== null && current !== document.body; current = current.parentElement) {
    if (getComputedStyle(current).position !== 'fixed') continue
    const rect = current.getBoundingClientRect()
    if (rect.width >= width * 0.9 && rect.height >= height * 0.9) return current
  }
  return undefined
}

/**
 * 手前に別の要素が重なって、押せない要素か。
 * 中心と2つの角を調べ、どれも別の要素に当たったら隠れているとする。
 * 画面の外の点は調べられないので、画面の外にある要素は、画面全体を覆う層があり、その外にあれば隠れているとする
 */
function isCovered(element: Element, rect: DOMRect, blockingLayer: Element | undefined): boolean {
  const view = element.ownerDocument.defaultView
  if (view === null) return false
  const root = element.getRootNode()
  const finder = root instanceof ShadowRoot || root instanceof Document ? root : element.ownerDocument
  const points = [
    { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 },
    { x: rect.left + Math.min(PROBE_MARGIN, rect.width / 2), y: rect.top + Math.min(PROBE_MARGIN, rect.height / 2) },
    { x: rect.right - Math.min(PROBE_MARGIN, rect.width / 2), y: rect.bottom - Math.min(PROBE_MARGIN, rect.height / 2) },
  ].filter(({ x, y }) => x >= 0 && y >= 0 && x < view.innerWidth && y < view.innerHeight)
  if (points.length === 0) return blockingLayer !== undefined && !containsComposed(blockingLayer, element)
  return points.every(({ x, y }) => {
    const hit = finder.elementFromPoint(x, y)
    // 当たったのが自分か、その中か外側（pointer-events:none のときなど）なら、隠れていない
    return hit !== null && !containsComposed(element, hit) && !containsComposed(hit, element)
  })
}

/** 押せる要素として番号を振るか。大きさが0のものと、隠れているものは振らない */
function isOperable(element: Element, blockingLayer: Element | undefined): boolean {
  const rect = visibleRect(element)
  return rect !== undefined && !isCovered(element, rect, blockingLayer)
}

/** 開いているモーダル。あれば、裏の画面は操作できないので、モーダルの中だけを読む */
function openModal(): Element | undefined {
  const candidates = [...document.querySelectorAll('dialog[open], [aria-modal="true"]')].filter(
    (element) =>
      (element.matches('dialog:modal') || element.getAttribute('aria-modal') === 'true') &&
      element.checkVisibility() &&
      visibleRect(element) !== undefined,
  )
  // 重なっているときは、後から開いたもの（文書の後ろにあるもの）が手前にある
  return candidates.at(-1)
}

/** 推定で押せるとした要素の役割の表記。href のない a はリンクとして扱う */
function inferredRole(element: Element): string {
  return element.tagName === 'A' ? 'link' : 'clickable'
}

function stateOf(element: Element, role: string): string[] {
  const states: string[] = []
  for (const attribute of ['aria-expanded', 'aria-selected', 'aria-pressed', 'aria-current']) {
    const value = element.getAttribute(attribute)
    if (value !== null && value !== '') states.push(`${attribute.slice(5)}=${value}`)
  }
  if (role === 'checkbox' || role === 'radio' || role === 'switch') {
    const checked =
      element instanceof HTMLInputElement ? String(element.checked) : (element.getAttribute('aria-checked') ?? 'false')
    states.push(`checked=${checked}`)
  }
  if (isDisabled(element)) states.push('disabled')
  if (element.hasAttribute('required') || element.getAttribute('aria-required') === 'true') states.push('required')
  return states
}

/** select の選択肢。どれが選ばれているかは出さない（利用者が選んだ内容のため） */
function optionsOf(element: Element): string | undefined {
  if (!(element instanceof HTMLSelectElement)) return undefined
  const labels = [...element.options].map((option) => normalize(option.label))
  const shown = labels.slice(0, MAX_OPTIONS).join(' / ')
  const rest = labels.length - MAX_OPTIONS
  return rest > 0 ? `${shown} / …ほか${rest}件` : shown
}

/**
 * 要素の名前。役割のない要素は仕様上名前を持たないので、推定で押せるとしたものは中の文字を使う。
 * 入力欄では中の文字を使わない。利用者が書いた文章のため
 */
function nameOf(element: Element, useText: boolean): string {
  const name = normalize(computeAccessibleName(element))
  if (name !== '' || !useText) return truncate(name)
  return truncate(normalize(element.textContent ?? ''))
}

/** 押せる要素に番号を振り、1行の表記を返す。押せない状態なら undefined */
function describeInteractive(element: Element, role: string, ctx: Context, inferred = false): string | undefined {
  if (!isOperable(element, ctx.blockingLayer)) return undefined
  const index = ctx.elements.size
  ctx.elements.set(index, element)
  const parts = [`[${index}] ${role}`]
  const name = nameOf(element, inferred)
  if (name !== '') parts.push(JSON.stringify(name))
  const placeholder = element.getAttribute('placeholder')
  if (placeholder !== null && normalize(placeholder) !== '' && normalize(placeholder) !== name) {
    parts.push(`placeholder=${JSON.stringify(normalize(placeholder))}`)
  }
  parts.push(...stateOf(element, role))
  const options = optionsOf(element)
  if (options !== undefined) parts.push(`options: ${options}`)
  return parts.join(' ')
}

/** 子のノード。開いた Shadow DOM と slot、同じサイトの iframe もたどる */
function childNodesOf(node: Node): Node[] {
  if (node instanceof HTMLSlotElement) {
    const assigned = node.assignedNodes({ flatten: true })
    return assigned.length > 0 ? assigned : [...node.childNodes]
  }
  if (node instanceof HTMLIFrameElement) {
    try {
      const body = node.contentDocument?.body
      return body === undefined || body === null ? [] : [body]
    } catch {
      return []
    }
  }
  if (node instanceof Element && node.shadowRoot !== null) return [...node.shadowRoot.childNodes]
  return [...node.childNodes]
}

/** 表のセルなど、1行にまとめたい範囲を文字列にする。中の押せる要素には番号を振る */
function inlineText(node: Node, ctx: Context): string {
  const tokens: string[] = []
  const visit = (current: Node): void => {
    if (current instanceof Text) {
      const text = normalize(current.data)
      const parent = current.parentElement
      if (text !== '' && (parent === null || !isInvisibleItself(parent))) tokens.push(text)
      return
    }
    if (!(current instanceof Element) || isExcludedSubtree(current)) return
    const role = roleOf(current)
    if (INTERACTIVE_ROLES.has(role)) {
      const line = describeInteractive(current, role, ctx)
      if (line !== undefined) tokens.push(line)
      return
    }
    if (role === 'img') {
      const name = nameOf(current, false)
      if (name !== '') tokens.push(`img ${JSON.stringify(name)}`)
      return
    }
    if (looksClickable(current)) {
      const line = describeInteractive(current, inferredRole(current), ctx, true)
      if (line !== undefined) tokens.push(line)
      return
    }
    for (const child of childNodesOf(current)) visit(child)
  }
  for (const child of childNodesOf(node)) visit(child)
  return tokens.join(' ')
}

function rowsOf(table: Element): Element[] {
  if (table instanceof HTMLTableElement) return [...table.rows]
  return [...table.querySelectorAll('[role="row"]')]
}

function cellsOf(row: Element): Element[] {
  if (row instanceof HTMLTableRowElement) return [...row.cells]
  return [...row.querySelectorAll('[role="cell"], [role="gridcell"], [role="columnheader"], [role="rowheader"]')]
}

function writeTable(table: Element, depth: number, ctx: Context): void {
  const indent = '  '.repeat(depth)
  const name = normalize(computeAccessibleName(table))
  ctx.lines.push(`${indent}table${name === '' ? '' : ` ${JSON.stringify(name)}`}`)
  for (const row of rowsOf(table)) {
    if (isExcludedSubtree(row)) continue
    const cells = cellsOf(row).filter((cell) => !isExcludedSubtree(cell))
    if (cells.length === 0) continue
    ctx.lines.push(`${indent}  | ${cells.map((cell) => inlineText(cell, ctx)).join(' | ')} |`)
  }
}

function walk(node: Node, depth: number, ctx: Context): void {
  const indent = '  '.repeat(depth)
  if (node instanceof Text) {
    const text = normalize(node.data)
    const parent = node.parentElement
    if (text !== '' && (parent === null || !isInvisibleItself(parent))) ctx.lines.push(`${indent}${text}`)
    return
  }
  if (!(node instanceof Element)) {
    for (const child of childNodesOf(node)) walk(child, depth, ctx)
    return
  }
  if (isExcludedSubtree(node)) return

  const role = roleOf(node)
  if (INTERACTIVE_ROLES.has(role)) {
    const line = describeInteractive(node, role, ctx)
    if (line !== undefined) ctx.lines.push(`${indent}${line}`)
    return
  }
  if (role === 'heading') {
    const level = node.getAttribute('aria-level') ?? /^H([1-6])$/.exec(node.tagName)?.[1] ?? '?'
    // 見出しの中のリンクなどにも番号を振る
    ctx.lines.push(`${indent}heading(${level}) ${inlineText(node, ctx)}`)
    return
  }
  if (role === 'img') {
    const name = nameOf(node, false)
    if (name !== '') ctx.lines.push(`${indent}img ${JSON.stringify(name)}`)
    return
  }
  if (role === 'table' || role === 'grid') {
    writeTable(node, depth, ctx)
    return
  }
  if (looksClickable(node)) {
    const line = describeInteractive(node, inferredRole(node), ctx, true)
    if (line !== undefined) ctx.lines.push(`${indent}${line}`)
    return
  }
  if (LANDMARK_ROLES.has(role)) {
    const name = normalize(computeAccessibleName(node))
    ctx.lines.push(`${indent}${role}${name === '' ? '' : ` ${JSON.stringify(name)}`}`)
    for (const child of childNodesOf(node)) walk(child, depth + 1, ctx)
    return
  }
  for (const child of childNodesOf(node)) walk(child, depth, ctx)
}

export async function readWithAccessibilityTree(): Promise<ReadResult> {
  const ctx: Context = { lines: [], elements: new Map(), blockingLayer: findBlockingLayer() }
  walk(openModal() ?? document.body, 0, ctx)
  return { page: { title: document.title, content: ctx.lines.join('\n') }, elements: ctx.elements }
}
