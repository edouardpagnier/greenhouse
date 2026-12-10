import type { Step } from './api'

const kinds: [RegExp, (n: number) => string][] = [
  [/^Bash/, (n) => `ran ${n} ${n === 1 ? 'command' : 'commands'}`],
  [/^(Read|NotebookRead)$/, (n) => `read ${n} ${n === 1 ? 'file' : 'files'}`],
  [/^(Edit|MultiEdit|Write|NotebookEdit)$/, (n) => `made ${n} ${n === 1 ? 'edit' : 'edits'}`],
  [/^(Grep|Glob|LS|ToolSearch)$/, (n) => `searched ${n === 1 ? 'once' : `${n} times`}`],
  [/^Web/, (n) => `looked at the web ${n === 1 ? 'once' : `${n} times`}`],
  [/^(Agent|Task)$/, (n) => `asked ${n} ${n === 1 ? 'helper' : 'helpers'}`],
]

/** "Ran 3 commands, read 1 file". */
export function summary(steps: Step[]): string {
  const counts = new Map<(n: number) => string, number>()
  let others = 0
  for (const s of steps) {
    const kind = kinds.find(([name]) => name.test(s.tool))
    if (kind) counts.set(kind[1], (counts.get(kind[1]) ?? 0) + 1)
    else others++
  }
  const parts = [...counts].map(([say, n]) => say(n))
  if (others) parts.push(`used ${others} ${parts.length ? 'other ' : ''}${others === 1 ? 'tool' : 'tools'}`)
  const failed = steps.filter((s) => s.failed).length
  const text = parts.join(', ') + (failed ? `, ${failed} failed` : '')
  return text.charAt(0).toUpperCase() + text.slice(1)
}
