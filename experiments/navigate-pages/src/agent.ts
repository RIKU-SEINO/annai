// 1つの問題を、目的を果たすか手数の上限に達するまで解く
import type Anthropic from '@anthropic-ai/sdk'
import type { Browser } from 'puppeteer-core'
import { z } from 'zod'
import { extraMoves, isSuccess } from './grade'
import { askJson, FatalApiError, type Effort } from './llm'
import {
  PLAN_SCHEMA,
  PLAN_SYSTEM,
  actionSchema,
  summarizeStep,
  systemPrompt,
  userMessage,
  type HistoryItem,
} from './prompt'
import { SiteSession } from './site'
import { ACTION_TYPES, type Action, type Condition, type Outcome, type Step, type Task, type TaskResult, type Usage } from './types'

/** 1問あたりの手数の上限。いちばん長い問題の最短手数の3倍 */
export const MAX_MOVES = 12

const actionParser: z.ZodType<Action> = z.object({
  type: z.enum(ACTION_TYPES),
  target: z.number().int().nullable(),
  value: z.string().nullable(),
  message: z.string(),
})

const planParser = z.object({ plan: z.string() })

export type RunSettings = { client: Anthropic; browser: Browser; model: string; effort: Effort; condition: Condition }

function addUsage(total: Usage, usage: Usage): void {
  total.inputTokens += usage.inputTokens
  total.outputTokens += usage.outputTokens
}

export async function runTask(task: Task, settings: RunSettings): Promise<TaskResult> {
  const { client, browser, model, effort, condition } = settings
  const started = performance.now()
  const usage: Usage = { inputTokens: 0, outputTokens: 0 }
  const steps: Step[] = []
  const history: HistoryItem[] = []
  let plan: string | null = null
  let outcome: Outcome = 'step-limit'
  let message: string | null = null
  let moves = 0
  let error: string | undefined

  const session = await SiteSession.open(browser, task.start)
  try {
    if (condition === 'plan') {
      const first = await session.read()
      const answer = await askJson(client, {
        model,
        effort,
        system: PLAN_SYSTEM,
        user: userMessage({ goal: task.goal, page: first, history: null, plan: null }),
        schema: PLAN_SCHEMA,
        parser: planParser,
      })
      plan = answer.value.plan
      addUsage(usage, answer.usage)
    }

    for (;;) {
      const page = await session.read()
      const path = session.path()
      if (task.expect.type === 'reach' && task.expect.pages.includes(path)) {
        outcome = 'reached'
        break
      }
      if (moves >= MAX_MOVES) break

      const stepStarted = performance.now()
      const answer = await askJson(client, {
        model,
        effort,
        system: systemPrompt(condition),
        user: userMessage({ goal: task.goal, page, history: condition === 'base' ? null : history, plan }),
        schema: actionSchema(condition),
        parser: actionParser,
      })
      addUsage(usage, answer.usage)
      const action = answer.value
      const step: Step = {
        page: path,
        title: page.title,
        action,
        usage: answer.usage,
        seconds: (performance.now() - stepStarted) / 1000,
      }
      steps.push(step)

      if (action.type === 'explain' || action.type === 'finish') {
        outcome = action.type === 'explain' ? 'explained' : 'finished'
        message = action.message
        break
      }
      const done = await perform(session, action)
      if (!done) step.failed = true
      history.push(summarizeStep(step, page.content))
      moves++
    }
  } catch (caught) {
    if (caught instanceof FatalApiError) throw caught
    outcome = 'error'
    error = caught instanceof Error ? caught.message : String(caught)
  } finally {
    await session.close()
  }

  const success = isSuccess(task.expect, outcome, message)
  return {
    id: task.id,
    scene: task.scene,
    condition,
    model,
    success,
    outcome,
    moves,
    extraMoves: extraMoves(task.expect, success, moves),
    message,
    plan,
    steps,
    usage,
    seconds: (performance.now() - started) / 1000,
    ...(error === undefined ? {} : { error }),
  }
}

async function perform(session: SiteSession, action: Action): Promise<boolean> {
  switch (action.type) {
    case 'click':
      return action.target !== null && session.click(action.target)
    case 'input':
      return action.target !== null && action.value !== null && session.input(action.target, action.value)
    case 'back':
      return session.back()
    case 'explain':
    case 'finish':
      return true
  }
}
