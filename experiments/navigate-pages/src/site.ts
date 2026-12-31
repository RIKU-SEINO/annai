// ヘッドレスの Chrome で架空のサイトを開き、読み取りと操作をする
import { readFile } from 'node:fs/promises'
import { join, relative } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import type { Browser, Page } from 'puppeteer-core'
import { BROWSER_BUNDLE, SITES_DIR, VIEWPORT } from './common'
import type { PageSnapshot } from './types'

/** 押した後、ページの移動を待つ時間（ミリ秒）。移動しない要素もあるので短くする */
const NAVIGATION_WAIT_MS = 1500

export class SiteSession {
  private constructor(
    private readonly page: Page,
    private readonly bundle: string,
  ) {}

  static async open(browser: Browser, start: string): Promise<SiteSession> {
    const page = await browser.newPage()
    await page.setViewport(VIEWPORT)
    await page.goto(pathToFileURL(join(SITES_DIR, start)).href, { waitUntil: 'load' })
    return new SiteSession(page, await readFile(BROWSER_BUNDLE, 'utf8'))
  }

  /** いま開いているページの、sites/ からのパス。クエリは除く */
  path(): string {
    const url = new URL(this.page.url())
    url.search = ''
    url.hash = ''
    return relative(SITES_DIR, fileURLToPath(url))
  }

  async read(): Promise<PageSnapshot> {
    await this.ensureBundle()
    return this.page.evaluate(() => window.annaiRead())
  }

  /** 番号の要素を押す。番号が古いか、ないときは false */
  async click(index: number): Promise<boolean> {
    await this.ensureBundle()
    const navigation = this.page
      .waitForNavigation({ waitUntil: 'load', timeout: NAVIGATION_WAIT_MS })
      .catch(() => null)
    const clicked = await this.page.evaluate((i) => window.annaiClick(i), index)
    await navigation
    return clicked
  }

  async input(index: number, value: string): Promise<boolean> {
    await this.ensureBundle()
    return this.page.evaluate((i, v) => window.annaiInput(i, v), index, value)
  }

  /** 前のページに戻る。戻る先がなければ false */
  async back(): Promise<boolean> {
    const before = this.page.url()
    // file:// のページでは応答が null になることがあるので、URLが変わったかで判断する
    await this.page.goBack({ waitUntil: 'load' })
    return this.page.url() !== before
  }

  async close(): Promise<void> {
    await this.page.close()
  }

  /** ページを移動すると差し込んだスクリプトが消えるので、なければ入れ直す */
  private async ensureBundle(): Promise<void> {
    const loaded = await this.page.evaluate(() => typeof window.annaiRead === 'function')
    if (!loaded) await this.page.evaluate(this.bundle)
  }
}
