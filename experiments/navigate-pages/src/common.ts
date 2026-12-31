import { resolve, join } from 'node:path'

export const ROOT = resolve(import.meta.dirname, '..')
export const SITES_DIR = join(ROOT, 'sites')
export const TASKS_PATH = join(ROOT, 'tasks.json')
export const RESULTS_DIR = join(ROOT, 'results')
export const BROWSER_BUNDLE = join(ROOT, 'dist/browser.js')
export const CHROME_PATH =
  process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'

/** 画面の大きさ。番号の振り方がレイアウトで変わるため、固定する */
export const VIEWPORT = { width: 1280, height: 900 } as const

/** `--name value` か `--name=value` の値を返す */
export function optionValue(name: string): string | undefined {
  const args = process.argv.slice(2)
  for (const [i, arg] of args.entries()) {
    if (arg === `--${name}`) return args[i + 1]
    if (arg.startsWith(`--${name}=`)) return arg.slice(name.length + 3)
  }
  return undefined
}

/** カンマ区切りの値を、allowed のどれかに絞って返す */
export function listOption<T extends string>(name: string, allowed: readonly T[], fallback: readonly T[]): T[] {
  const value = optionValue(name)
  if (value === undefined) return [...fallback]
  return value.split(',').map((item) => {
    const found = allowed.find((candidate) => candidate === item.trim())
    if (found === undefined) throw new Error(`--${name} は ${allowed.join(' / ')} のどれか: ${item}`)
    return found
  })
}
