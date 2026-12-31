import assert from 'node:assert/strict'
import { test } from 'node:test'
import { actionSchema, allowedActions, summarizeStep, systemPrompt, targetText, userMessage } from './prompt'
import type { Step } from './types'

const content = '*[0]<a >マイページ />\nご予約一覧\n*[1]<input type=search name=q placeholder=サイト内検索 />\n*[2]<a  />'

test('base では戻れず、nav と plan では戻れる', () => {
  assert.deepEqual(allowedActions('base').includes('back'), false)
  assert.deepEqual(allowedActions('nav').includes('back'), true)
  const properties = actionSchema('plan').properties as { type: { enum: string[] } }
  assert.ok(properties.type.enum.includes('back'))
  assert.ok(!systemPrompt('base').includes('back：'))
  assert.ok(systemPrompt('plan').includes('見通し'))
})

test('番号の要素の文言を取り出す。文言がなければ番号を返す', () => {
  assert.equal(targetText(content, 0), 'マイページ')
  assert.equal(targetText(content, 2), '[2]')
  assert.equal(targetText(content, 9), '[9]')
})

test('履歴の1行と、依頼の文面', () => {
  const step: Step = {
    page: 'x.html',
    title: 'トップ',
    action: { type: 'input', target: 1, value: '領収書', message: '' },
    usage: { inputTokens: 0, outputTokens: 0 },
    seconds: 0,
  }
  const item = summarizeStep(step, content)
  assert.equal(item.summary, 'input「[1]」に「領収書」')
  const message = userMessage({ goal: '領収書がほしい', page: { title: 'トップ', content }, history: [item], plan: null })
  assert.ok(message.includes('1. 「トップ」で input'))
  assert.ok(!message.includes('見通し'))
  assert.ok(userMessage({ goal: 'x', page: { title: 't', content }, history: null, plan: null }).indexOf('これまで') === -1)
})
