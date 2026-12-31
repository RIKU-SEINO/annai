import { readFile } from 'node:fs/promises'
import { resolve, join } from 'node:path'
import type { Page } from 'puppeteer-core'

export const ROOT = resolve(import.meta.dirname, '../..')
export const CASES_DIR = join(ROOT, 'cases')
export const PAGES_DIR = join(ROOT, 'pages')
export const RESULTS_DIR = join(ROOT, 'results')
export const BROWSER_BUNDLE = resolve(import.meta.dirname, '../dist/browser.js')
export const CHROME_PATH =
  process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'

/** 画面の大きさ。番号の振り方がレイアウトで変わるため、どのスクリプトでも同じにする */
export const VIEWPORT = { width: 1280, height: 900 } as const

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/**
 * 読み取り用のスクリプトをページに入れる。
 * MHTMLのページでは <script> の差し込みが動かないため、DevToolsから直接実行する
 */
export async function injectBrowserBundle(page: Page): Promise<void> {
  const source = await readFile(BROWSER_BUNDLE, 'utf8')
  await page.evaluate(source)
}
