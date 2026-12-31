// 結果の集計と書き出し
import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { costOf } from './llm'
import { RESULTS_DIR } from './common'
import { SCENES, type Condition, type Scene, type TaskResult } from './types'

export type Summary = {
  condition: Condition
  model: string
  total: number
  success: number
  byScene: Record<Scene, { total: number; success: number }>
  /** 正解した問題の、最短より多かった手数の平均 */
  avgExtraMoves: number | null
  avgInputTokens: number
  avgOutputTokens: number
  /** 1問あたりの時間の中央値（秒） */
  p50Seconds: number
  costPerTask: number | null
  errors: number
}

function average(values: number[]): number | null {
  return values.length === 0 ? null : values.reduce((sum, value) => sum + value, 0) / values.length
}

export function median(values: number[]): number {
  if (values.length === 0) return 0
  const sorted = [...values].sort((a, b) => a - b)
  const middle = Math.floor(sorted.length / 2)
  const upper = sorted[middle] ?? 0
  return sorted.length % 2 === 1 ? upper : ((sorted[middle - 1] ?? 0) + upper) / 2
}

export function summarize(condition: Condition, model: string, results: TaskResult[]): Summary {
  const byScene = Object.fromEntries(
    SCENES.map((scene) => {
      const inScene = results.filter((result) => result.scene === scene)
      return [scene, { total: inScene.length, success: inScene.filter((result) => result.success).length }]
    }),
  ) as Record<Scene, { total: number; success: number }>
  const costs = results.map((result) => costOf(model, result.usage))
  const knownCosts = costs.filter((cost): cost is number => cost !== null)
  return {
    condition,
    model,
    total: results.length,
    success: results.filter((result) => result.success).length,
    byScene,
    avgExtraMoves: average(results.flatMap((result) => (result.extraMoves === null ? [] : [result.extraMoves]))),
    avgInputTokens: average(results.map((result) => result.usage.inputTokens)) ?? 0,
    avgOutputTokens: average(results.map((result) => result.usage.outputTokens)) ?? 0,
    p50Seconds: median(results.map((result) => result.seconds)),
    costPerTask: knownCosts.length === costs.length ? average(knownCosts) : null,
    errors: results.filter((result) => result.outcome === 'error').length,
  }
}

export function printResult(result: TaskResult): void {
  const mark = result.success ? '○' : '×'
  const route = result.steps.map((step) => `${step.page}:${step.action.type}`).join(' → ')
  console.log(`${mark} ${result.id.padEnd(24)} ${result.outcome.padEnd(10)} ${result.moves}手  ${route}`)
  if (result.message !== null && !result.success) console.log(`    ${result.message}`)
  if (result.error !== undefined) console.log(`    エラー: ${result.error}`)
}

export function printSummaries(summaries: Summary[]): void {
  const sceneHeaders = SCENES.join(' | ')
  console.log(`\n| 条件 | モデル | 正解 | ${sceneHeaders} | 余分な手数（平均） | 入力トークン（平均） | 出力トークン（平均） | 時間 p50 | 1問の費用 | エラー |`)
  console.log(`|${' --- |'.repeat(9 + SCENES.length)}`)
  for (const s of summaries) {
    const scenes = SCENES.map((scene) => `${s.byScene[scene].success} / ${s.byScene[scene].total}`).join(' | ')
    const extra = s.avgExtraMoves === null ? '-' : s.avgExtraMoves.toFixed(1)
    const cost = s.costPerTask === null ? '-' : `$${s.costPerTask.toFixed(4)}`
    console.log(
      `| ${s.condition} | ${s.model} | ${s.success} / ${s.total} | ${scenes} | ${extra} | ${Math.round(s.avgInputTokens)} | ${Math.round(s.avgOutputTokens)} | ${s.p50Seconds.toFixed(1)}秒 | ${cost} | ${s.errors} |`,
    )
  }
}

export type RunFile = { condition: Condition; model: string; effort: string; startedAt: string; summary: Summary; results: TaskResult[] }

export async function writeRun(run: RunFile): Promise<string> {
  await mkdir(RESULTS_DIR, { recursive: true })
  const stamp = run.startedAt.replace(/[-:]/g, '').replace(/\..*$/, '')
  const path = join(RESULTS_DIR, `run-${stamp}-${run.condition}-${run.model}.json`)
  await writeFile(path, `${JSON.stringify(run, null, 2)}\n`)
  return path
}
