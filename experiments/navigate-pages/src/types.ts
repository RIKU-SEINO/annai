// 実験の型。問題、条件、操作、結果

/** 比べる条件。後のものほど手を足していく */
export const CONDITIONS = ['base', 'nav', 'plan'] as const
export type Condition = (typeof CONDITIONS)[number]

/** 詰まりそうな場面の種類 */
export const SCENES = ['mismatch', 'other-site', 'dead-end', 'impossible'] as const
export type Scene = (typeof SCENES)[number]

export type Expect =
  /** pages のどれかにたどり着けば正解 */
  | { type: 'reach'; pages: string[]; minSteps: number }
  /** 説明だけを返し、その中に keywords のどれかが入っていれば正解 */
  | { type: 'explain'; keywords: string[]; minSteps: number }

export type Task = {
  id: string
  scene: Scene
  /** sites/ からのパス */
  start: string
  goal: string
  expect: Expect
  note?: string
}

export const ACTION_TYPES = ['click', 'input', 'back', 'explain', 'finish'] as const
export type ActionType = (typeof ACTION_TYPES)[number]

export type Action = {
  type: ActionType
  target: number | null
  value: string | null
  message: string
}

/** 画面の構造。URLは送らない（docs/design.md の未決事項） */
export type PageSnapshot = { title: string; content: string }

export type Usage = { inputTokens: number; outputTokens: number }

export type Step = {
  /** sites/ からのパス */
  page: string
  title: string
  action: Action
  usage: Usage
  seconds: number
  /** 番号が見つからない、戻る先がないなどで、操作できなかった */
  failed?: true
}

export type Outcome =
  | 'reached' // 正解のページにたどり着いた
  | 'explained' // 説明だけを返して止まった
  | 'finished' // 終わったと返して止まった
  | 'step-limit' // 手数の上限に達した
  | 'error'

export type TaskResult = {
  id: string
  scene: Scene
  condition: Condition
  model: string
  success: boolean
  outcome: Outcome
  /** 押した、入力した、戻った回数 */
  moves: number
  /** 最短の手数より何手多いか。失敗したときは null */
  extraMoves: number | null
  message: string | null
  plan: string | null
  steps: Step[]
  usage: Usage
  seconds: number
  error?: string
}
