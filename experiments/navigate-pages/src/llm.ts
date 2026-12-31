// Claude への問い合わせ。返答は JSON Schema で形を決め、zod で確かめる
import Anthropic from '@anthropic-ai/sdk'
import type { z } from 'zod'
import type { Usage } from './types'

export type Effort = 'low' | 'medium' | 'high' | 'xhigh' | 'max'

const FALLBACK_BETA = 'server-side-fallback-2026-07-01'
const MAX_TOKENS = 8000

/** 100万トークンあたりの料金（ドル） */
export const PRICES: Record<string, { input: number; output: number }> = {
  'claude-haiku-5-5': { input: 0.1, output: 0.5 },
  'claude-sonnet-5-6': { input: 2, output: 10 },
  'claude-opus-5-6': { input: 4, output: 20 },
}

/** 続けても無駄なエラー（認証、残高、モデル名の誤りなど）。ここで実験を止める */
export class FatalApiError extends Error {}

/** Haiku には、断られたときに別のモデルで続ける仕組みがない */
function supportsFallbacks(model: string): boolean {
  return !model.startsWith('claude-haiku')
}

export type JsonRequest<T> = {
  model: string
  effort: Effort
  system: string
  user: string
  schema: Record<string, unknown>
  parser: z.ZodType<T>
}

export async function askJson<T>(client: Anthropic, request: JsonRequest<T>): Promise<{ value: T; usage: Usage }> {
  const usage: Usage = { inputTokens: 0, outputTokens: 0 }
  // 形が合わずに止まったときは、1回だけ尋ね直す
  for (let attempt = 0; attempt < 2; attempt++) {
    const response = await send(client, request)
    usage.inputTokens += response.usage.input_tokens
    usage.outputTokens += response.usage.output_tokens
    if (response.stop_reason === 'schema_enforcement_failed') continue
    if (response.stop_reason !== 'end_turn') throw new Error(`返答が使えない: stop_reason=${response.stop_reason}`)
    const text = response.content.flatMap((block) => (block.type === 'text' ? [block.text] : [])).join('')
    return { value: request.parser.parse(JSON.parse(text)), usage }
  }
  throw new Error('返答が2回続けて形に合わなかった')
}

async function send<T>(client: Anthropic, request: JsonRequest<T>) {
  try {
    return await client.beta.messages.create({
      model: request.model,
      max_tokens: MAX_TOKENS,
      system: request.system,
      messages: [{ role: 'user', content: request.user }],
      output_config: { effort: request.effort, format: { type: 'json_schema', schema: request.schema } },
      ...(supportsFallbacks(request.model) ? { betas: [FALLBACK_BETA], fallbacks: 'default' as const } : {}),
    })
  } catch (error) {
    if (error instanceof Anthropic.APIError && [400, 401, 403, 404].includes(error.status ?? 0)) {
      throw new FatalApiError(`${error.status}: ${error.message}`)
    }
    throw error
  }
}

export function costOf(model: string, usage: Usage): number | null {
  const price = PRICES[model]
  if (price === undefined) return null
  return (usage.inputTokens * price.input + usage.outputTokens * price.output) / 1_000_000
}
