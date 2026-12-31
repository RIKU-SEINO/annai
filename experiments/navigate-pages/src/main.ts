// 問題を条件とモデルごとに解き、採点して results/ に書き出す
// 使い方：npm start
//         npm start -- --conditions base,nav --models claude-haiku-5-5 --only tetsudo
import Anthropic from '@anthropic-ai/sdk'
import puppeteer from 'puppeteer-core'
import { CHROME_PATH, TASKS_PATH, listOption, optionValue } from './common'
import { runTask } from './agent'
import { FatalApiError, PRICES, type Effort } from './llm'
import { printResult, printSummaries, summarize, writeRun, type Summary } from './report'
import { loadTasks } from './tasks'
import { CONDITIONS, type TaskResult } from './types'

const EFFORTS: readonly Effort[] = ['low', 'medium', 'high', 'xhigh', 'max']

async function main(): Promise<void> {
  const conditions = listOption('conditions', CONDITIONS, CONDITIONS)
  const models = listOption('models', Object.keys(PRICES), ['claude-sonnet-5-6'])
  const [effort] = listOption('effort', EFFORTS, ['medium'])
  if (effort === undefined) throw new Error('--effort が空')
  const only = optionValue('only')
  const tasks = (await loadTasks(TASKS_PATH)).filter((task) => only === undefined || task.id.includes(only))

  const client = new Anthropic()
  const browser = await puppeteer.launch({ executablePath: CHROME_PATH, headless: true })
  const summaries: Summary[] = []
  try {
    for (const model of models) {
      for (const condition of conditions) {
        console.log(`\n## ${condition} / ${model}（${tasks.length}問）`)
        const startedAt = new Date().toISOString()
        const results: TaskResult[] = []
        for (const task of tasks) {
          const result = await runTask(task, { client, browser, model, effort, condition })
          printResult(result)
          results.push(result)
        }
        const summary = summarize(condition, model, results)
        summaries.push(summary)
        console.log(`書き出した: ${await writeRun({ condition, model, effort, startedAt, summary, results })}`)
      }
    }
  } catch (error) {
    if (error instanceof FatalApiError) console.error(`止めた（続けても失敗するエラー）: ${error.message}`)
    throw error
  } finally {
    await browser.close()
    if (summaries.length > 0) printSummaries(summaries)
  }
}

await main()
