// 1つの画面を読み取り、LLMに渡す構造と、番号ごとのCSSセレクタを表示する。問題を作るときに使う
// 使い方：npm run inspect -- real/etax-top.mhtml --reader ax
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import puppeteer from 'puppeteer-core'
import { CHROME_PATH, PAGES_DIR, VIEWPORT, injectBrowserBundle, readerOption } from './common'

async function main(): Promise<void> {
  const pagePath = process.argv.slice(2).find((arg) => !arg.startsWith('--') && arg.includes('/'))
  const reader = readerOption()
  if (pagePath === undefined) throw new Error('pages/ からのパスを渡す')
  const browser = await puppeteer.launch({ executablePath: CHROME_PATH, headless: true })
  try {
    const page = await browser.newPage()
    await page.setViewport(VIEWPORT)
    await page.goto(pathToFileURL(join(PAGES_DIR, pagePath)).href, { waitUntil: 'load' })
    await injectBrowserBundle(page)
    const result = await page.evaluate((name) => window.annaiInspect(name), reader)
    console.log(`# ${result.page.title}\n`)
    console.log(result.page.content)
    console.log('\n# セレクタ')
    for (const [index, selector] of Object.entries(result.selectors)) console.log(`[${index}] ${selector}`)
  } finally {
    await browser.close()
  }
}

main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
})
