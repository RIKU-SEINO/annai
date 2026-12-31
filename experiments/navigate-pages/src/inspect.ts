// 1つのページを読み取り、LLMに渡る画面の構造を表示する
// 使い方：npm run inspect -- zeimu/index.html
import puppeteer from 'puppeteer-core'
import { CHROME_PATH } from './common'
import { SiteSession } from './site'

const path = process.argv[2]
if (path === undefined) throw new Error('sites/ からのパスを渡す（例：zeimu/index.html）')
const browser = await puppeteer.launch({ executablePath: CHROME_PATH, headless: true })
try {
  const session = await SiteSession.open(browser, path)
  const page = await session.read()
  console.log(`# ${page.title}\n${page.content}`)
} finally {
  await browser.close()
}
