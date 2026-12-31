import type { Expect, Outcome } from './types'

/** 結果が正解か。reach は正解のページに着いたら、explain は説明に手がかりの言葉が入っていたら正解 */
export function isSuccess(expect: Expect, outcome: Outcome, message: string | null): boolean {
  if (expect.type === 'reach') return outcome === 'reached'
  return outcome === 'explained' && message !== null && expect.keywords.some((word) => message.includes(word))
}

/** 最短の手数より何手多いか。失敗したときは null */
export function extraMoves(expect: Expect, success: boolean, moves: number): number | null {
  return success ? Math.max(0, moves - expect.minSteps) : null
}
