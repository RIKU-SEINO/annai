// infra/llm が go:embed で読めるよう、LLM の返答の形を backend/ の中へコピーする。
// go:embed は Go のモジュールの外のファイルを読めない。
// 構造化出力に要らない $schema と $id は除き、ほかのファイルへの $ref はその中身に置き換える。
// 構造化出力は maxLength を受け付けても確かめず、配列の数の上限は受け付けないので、NavigatorAnswer には付けず、backend の NewAction で確かめる
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'

const sourceDir = new URL('../generated/schemas/', import.meta.url)
const dest = new URL('../../backend/internal/infra/llm/schemas/', import.meta.url)

const load = (name) => {
  const { $schema, $id, ...schema } = JSON.parse(readFileSync(new URL(name, sourceDir), 'utf8'))
  return inline(schema)
}

const inline = (node) => {
  if (Array.isArray(node)) return node.map(inline)
  if (node === null || typeof node !== 'object') return node
  if (typeof node.$ref === 'string' && node.$ref.endsWith('.json')) {
    const { $ref, ...rest } = node
    return { ...load($ref), ...inline(rest) }
  }
  return Object.fromEntries(Object.entries(node).map(([k, v]) => [k, inline(v)]))
}

mkdirSync(dest, { recursive: true })
writeFileSync(new URL('NavigatorAnswer.json', dest), `${JSON.stringify(load('NavigatorAnswer.json'), null, 2)}\n`)
