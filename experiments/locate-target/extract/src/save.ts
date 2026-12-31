// pages/real-sources.json のページを、ヘッドレスのChromeで開いてMHTMLで保存する
// 使い方：npm run save            まだ保存していないページだけ
//         npm run save -- --force すべて保存し直す
import { access, mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import puppeteer from 'puppeteer-core'
import { CHROME_PATH, PAGES_DIR, isRecord, VIEWPORT } from './common'

/** how が manual のページは、自動アクセスを断られるため、Chromeで手で保存する（⌘S → ウェブページ、1 つのファイル） */
type Source = { page: string; url: string; how: 'auto' | 'manual' }

function parseSources(value: unknown): Source[] {
  if (!Array.isArray(value)) throw new Error('real-sources.json は配列にする')
  return value.map((item) => {
    if (
      isRecord(item) &&
      typeof item.page === 'string' &&
      typeof item.url === 'string' &&
      (item.how === 'auto' || item.how === 'manual')
    ) {
      return { page: item.page, url: item.url, how: item.how }
    }
    throw new Error(`形の合わない項目: ${JSON.stringify(item)}`)
  })
}

async function exists(path: string): Promise<boolean> {
  return access(path).then(
    () => true,
    () => false,
  )
}

async function main(): Promise<void> {
  const force = process.argv.includes('--force')
  const raw: unknown = JSON.parse(await readFile(join(PAGES_DIR, 'real-sources.json'), 'utf8'))
  const sources = parseSources(raw)
  const browser = await puppeteer.launch({ executablePath: CHROME_PATH, headless: true })
  try {
    for (const { page: pagePath, url, how } of sources) {
      const out = join(PAGES_DIR, pagePath)
      if (how === 'manual') {
        if (!(await exists(out))) console.log(`手で保存する: ${url} → pages/${pagePath}`)
        continue
      }
      if (!force && (await exists(out))) continue
      const page = await browser.newPage()
      try {
        await page.setViewport(VIEWPORT)
        const response = await page.goto(url, { waitUntil: 'networkidle2', timeout: 60_000 })
        // 自動アクセスを断るサイトは、403などのページを返す。保存しない
        if (response === null || !response.ok()) {
          console.error(`保存しない: ${url}（${response?.status() ?? '応答なし'}）`)
          continue
        }
        const cdp = await page.createCDPSession()
        const { data } = await cdp.send('Page.captureSnapshot', { format: 'mhtml' })
        await mkdir(dirname(out), { recursive: true })
        await writeFile(out, data)
        console.log(`保存した: ${pagePath}（${await page.title()}）`)
      } catch (error: unknown) {
        console.error(`保存できなかった: ${url}: ${error instanceof Error ? error.message : error}`)
      } finally {
        await page.close()
      }
    }
  } finally {
    await browser.close()
  }
}

main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
})
