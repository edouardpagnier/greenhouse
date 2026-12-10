import { expect, it } from 'vitest'
import { summary } from './steps'

const step = (tool: string, failed = false) => ({ tool, detail: '', done: true, failed })

it('sums up what Claude did', () => {
  expect(summary([step('Bash'), step('Read'), step('Bash')])).toBe('Ran 2 commands, read 1 file')
  expect(summary([step('Edit', true), step('mcp__x')])).toBe('Made 1 edit, used 1 other tool, 1 failed')
  expect(summary([step('mcp__x'), step('mcp__y')])).toBe('Used 2 tools')
})
