import { readFile } from 'node:fs/promises'
import { z } from 'zod'
import { SCENES, type Task } from './types'

const expectSchema = z.discriminatedUnion('type', [
  z.object({ type: z.literal('reach'), pages: z.array(z.string()).min(1), minSteps: z.number().int().min(1) }),
  z.object({ type: z.literal('explain'), keywords: z.array(z.string()).min(1), minSteps: z.number().int().min(0) }),
])

const taskSchema = z.object({
  id: z.string(),
  scene: z.enum(SCENES),
  start: z.string(),
  goal: z.string(),
  expect: expectSchema,
  note: z.string().optional(),
})

export async function loadTasks(path: string): Promise<Task[]> {
  const tasks: Task[] = z.array(taskSchema).parse(JSON.parse(await readFile(path, 'utf8')))
  const ids = new Set<string>()
  for (const task of tasks) {
    if (ids.has(task.id)) throw new Error(`問題の id が重複している: ${task.id}`)
    ids.add(task.id)
  }
  return tasks
}
