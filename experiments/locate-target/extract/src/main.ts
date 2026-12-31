// cases/*.json の画面を読み取り、results/extracted-<読み取り方>.json に書き出す
// 使い方：npm run extract -- --reader ax        読み取り方を選ぶ（既定は page-agent）
//         npm run extract -- --reader ax --all  採点から外した問題も含める
import { readdir, readFile, writeFile, mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import puppeteer from 'puppeteer-core'
import type { ActionType, Case, ExtractedCase, ExtractedFile } from './types'
import {
  CASES_DIR,
  CHROME_PATH,
  PAGES_DIR,
  RESULTS_DIR,
  VIEWPORT,
  extractedPath,
  injectBrowserBundle,
  isRecord,
  readerOption,
} from './common'

const ACTION_TYPES: readonly ActionType[] = ['click', 'input', 'explain']

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'string')
}

function parseActionType(value: unknown): ActionType | undefined {
  return ACTION_TYPES.find((type) => type === value)
}

function parseCase(value: unknown, source: string): Case {
  if (isRecord(value) && isRecord(value.expect)) {
    const { id, page, goal, note, exclude } = value
    const type = parseActionType(value.expect.type)
    const selectors = value.expect.selectors
    if (
      typeof id === 'string' &&
      typeof page === 'string' &&
      typeof goal === 'string' &&
      type !== undefined &&
      isStringArray(selectors) &&
      (note === undefined || typeof note === 'string') &&
      (exclude === undefined || typeof exclude === 'string')
    ) {
      return { id, page, goal, expect: { type, selectors }, note, exclude }
    }
  }
  throw new Error(`${source} に形の合わない問題がある: ${JSON.stringify(value)}`)
}

async function loadCases(): Promise<Case[]> {
  const files = (await readdir(CASES_DIR)).filter((name) => name.endsWith('.json')).sort()
  const cases: Case[] = []
  for (const file of files) {
    const parsed: unknown = JSON.parse(await readFile(join(CASES_DIR, file), 'utf8'))
    if (!Array.isArray(parsed)) throw new Error(`${file} は問題の配列にする`)
    cases.push(...parsed.map((item) => parseCase(item, file)))
  }
  const ids = new Set<string>()
  for (const { id } of cases) {
    if (ids.has(id)) throw new Error(`問題のidが重複している: ${id}`)
    ids.add(id)
  }
  return cases
}

async function main(): Promise<void> {
  const reader = readerOption()
  const includeExcluded = process.argv.includes('--all')
  const cases = await loadCases()
  console.log(`読み取り方: ${reader}`)
  const browser = await puppeteer.launch({ executablePath: CHROME_PATH, headless: true })
  const extracted: ExtractedCase[] = []
  const problems: string[] = []
  try {
    for (const testCase of cases) {
      if (testCase.exclude !== undefined && !includeExcluded) {
        console.log(`${testCase.id}: 採点から外す（${testCase.exclude}）`)
        continue
      }
      const page = await browser.newPage()
      try {
        await page.setViewport(VIEWPORT)
        await page.goto(pathToFileURL(join(PAGES_DIR, testCase.page)).href, {
          waitUntil: 'load',
        })
        await injectBrowserBundle(page)
        const result = await page.evaluate(
          (name, selectors) => window.annaiExtract(name, selectors),
          reader,
          testCase.expect.selectors,
        )
        if (result.unmatchedSelectors.length > 0) {
          problems.push(`${testCase.id}: 番号の付いた要素に当たらない ${result.unmatchedSelectors.join(', ')}`)
        }
        extracted.push({
          id: testCase.id,
          goal: testCase.goal,
          page: result.page,
          expect: { type: testCase.expect.type, indices: result.answerIndices },
        })
        console.log(`${testCase.id}: 正解の番号 [${result.answerIndices.join(', ')}]`)
      } finally {
        await page.close()
      }
    }
  } finally {
    await browser.close()
  }

  if (problems.length > 0) {
    throw new Error(`問題の定義を直す:\n${problems.join('\n')}`)
  }
  await mkdir(RESULTS_DIR, { recursive: true })
  const output: ExtractedFile = { reader, generatedAt: new Date().toISOString(), cases: extracted }
  const outPath = extractedPath(reader)
  await writeFile(outPath, `${JSON.stringify(output, null, 2)}\n`)
  console.log(`${extracted.length}件を書き出した: ${outPath}`)
}

main().catch((error: unknown) => {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
})
