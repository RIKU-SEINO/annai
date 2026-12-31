// 条件ごとのプロンプトと、返答の形
import type { Condition, PageSnapshot, Step } from './types'

const INTRO = `あなたは、初めて使うWebサイトで利用者が目的を果たすのを手伝う案内役です。
利用者の依頼と、いま開いている画面の構造を受け取り、次にすべき操作を1つだけ決めます。
操作を実行すると、新しい画面の構造が届きます。目的を果たすまで、これを繰り返します。

画面の構造の読み方：
- *[番号]<タグ 属性>文言 /> は、押したり入力したりできる要素です。番号で指します
- 番号のない行は、画面に書かれている文章です。要素の意味を判断する手がかりにします
- 字下げは、要素の入れ子を表します
`

const ACTIONS_BASE = `
操作の種類：
- click：target の要素を押す
- input：target の入力欄に value を入れるか、選択肢から value を選ぶ
- explain：説明だけをして、案内を終える。target は null。次のときに使う
  - 依頼が情報を知りたいもので、画面の内容から答えられるとき
  - このサイトでは目的を果たせないと分かったとき。どこでできるかが分かれば伝える
- finish：依頼された操作（申し込み、変更など）が、すでに終わっているとき。情報を答えるだけのときは使わない
`

const ACTION_BACK = `- back：前の画面に戻る。target は null
`

const RULES_BASE = `
決まり：
- target は、画面の構造にある番号だけを使う
- 確信が持てないときは、推測で押させずに explain を選び、分からないことを正直に伝える
- message は、なぜその操作なのかを利用者に伝える1〜2文の説明
`

const RULES_NAV = `
決まり：
- target は、画面の構造にある番号だけを使う
- message は、なぜその操作なのかを利用者に伝える1〜2文の説明

探し方：
- 押す場所が見当たらないときは、サイトマップ、よくある質問、ヘルプ、サイト内検索を使う
- 進んだ先で目的を果たせないと分かったら、back で戻るか、全体のメニューから別の道を試す
- これまでの操作を見て、同じ画面を行き来しない
- サイトの説明から、このサイトではできないと分かったら、explain でどこでできるかを伝える。説明を読む前に決めつけない
`

const RULES_PLAN = `- 最初に立てた見通しを参考にする。画面と合わなければ、見通しにこだわらない
`

export function systemPrompt(condition: Condition): string {
  switch (condition) {
    case 'base':
      return INTRO + ACTIONS_BASE + RULES_BASE
    case 'nav':
      return INTRO + ACTIONS_BASE + ACTION_BACK + RULES_NAV
    case 'plan':
      return INTRO + ACTIONS_BASE + ACTION_BACK + RULES_NAV + RULES_PLAN
  }
}

/** 条件ごとに使える操作 */
export function allowedActions(condition: Condition): string[] {
  return condition === 'base' ? ['click', 'input', 'explain', 'finish'] : ['click', 'input', 'back', 'explain', 'finish']
}

export function actionSchema(condition: Condition): Record<string, unknown> {
  return {
    type: 'object',
    properties: {
      type: { type: 'string', enum: allowedActions(condition) },
      target: { type: ['integer', 'null'] },
      value: { type: ['string', 'null'] },
      message: { type: 'string' },
    },
    required: ['type', 'target', 'value', 'message'],
    additionalProperties: false,
  }
}

/** page-agent の出力から、番号の要素の文言を取り出す。履歴に、何を押したかを書くため */
export function targetText(content: string, index: number): string {
  const line = content.split('\n').find((item) => item.includes(`[${index}]<`))
  if (line === undefined) return `[${index}]`
  const text = /\[\d+\]<[^>]*>(.*?)\s*\/>/.exec(line)?.[1]?.trim() ?? ''
  return text === '' ? `[${index}]` : text
}

export type HistoryItem = { title: string; summary: string }

/** 1手を、履歴の1行にする */
export function summarizeStep(step: Step, content: string): HistoryItem {
  const { action } = step
  const target = action.target === null ? '' : `「${targetText(content, action.target)}」`
  const value = action.value === null ? '' : `に「${action.value}」`
  const failed = step.failed === true ? '（できなかった）' : ''
  return { title: step.title, summary: `${action.type}${target}${value}${failed}` }
}

export function userMessage(input: {
  goal: string
  page: PageSnapshot
  history: HistoryItem[] | null
  plan: string | null
}): string {
  const parts = [`利用者の依頼：${input.goal}`]
  if (input.plan !== null) parts.push(`最初に立てた見通し：\n${input.plan}`)
  if (input.history !== null) {
    const lines = input.history.map((item, i) => `${i + 1}. 「${item.title}」で ${item.summary}`)
    parts.push(`これまでの操作：\n${lines.length === 0 ? 'なし' : lines.join('\n')}`)
  }
  parts.push(`いまの画面のタイトル：${input.page.title}`, `いまの画面の構造：\n${input.page.content}`)
  return parts.join('\n\n')
}

export const PLAN_SYSTEM = `あなたは、初めて使うWebサイトで利用者が目的を果たすのを手伝う案内役です。
利用者の依頼と、最初の画面の構造を見て、目的を果たすまでの道筋の見通しを立てます。
- このサイトや、似たサイトの作りについて知っていることがあれば使う
- 別のサイトや、窓口、アプリでしかできない可能性も考える
- 見通しは3〜5行の箇条書きにする。確かでないことは、確かでないと書く
`

export const PLAN_SCHEMA: Record<string, unknown> = {
  type: 'object',
  properties: { plan: { type: 'string' } },
  required: ['plan'],
  additionalProperties: false,
}
