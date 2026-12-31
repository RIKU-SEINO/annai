import assert from 'node:assert/strict'
import { test } from 'node:test'
import { extraMoves, isSuccess } from './grade'
import type { Expect } from './types'

const reach: Expect = { type: 'reach', pages: ['a/goal.html'], minSteps: 2 }
const explain: Expect = { type: 'explain', keywords: ['窓口', '役所'], minSteps: 1 }

test('reach は、着いたときだけ正解', () => {
  assert.equal(isSuccess(reach, 'reached', null), true)
  assert.equal(isSuccess(reach, 'explained', '分かりません'), false)
  assert.equal(isSuccess(reach, 'step-limit', null), false)
})

test('explain は、説明に手がかりの言葉が入っているときだけ正解', () => {
  assert.equal(isSuccess(explain, 'explained', '駅の窓口でお手続きください'), true)
  assert.equal(isSuccess(explain, 'explained', 'このサイトではできません'), false)
  assert.equal(isSuccess(explain, 'finished', '駅の窓口で'), false)
})

test('余分な手数は、正解したときだけ数える', () => {
  assert.equal(extraMoves(reach, true, 5), 3)
  assert.equal(extraMoves(reach, true, 1), 0)
  assert.equal(extraMoves(reach, false, 5), null)
})
