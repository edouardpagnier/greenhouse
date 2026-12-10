// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'
vi.hoisted(() => void (window.matchMedia = (() => ({ matches: false, addEventListener() {} })) as never))
import { Terminal } from '@xterm/xterm'
import { pasteable, pastes, promptBox } from './promptbox'

const line = '─'.repeat(40)
async function box(screen: string[], up: number, right = 2) {
  const t = new Terminal({ cols: 40, rows: 12, allowProposedApi: true })
  await new Promise<void>((r) => t.write(`\x1b[?1049h${screen.join('\r\n')}\x1b[${up}A\r\x1b[${right}C`, r))
  return promptBox(t.buffer.active)
}

it('finds the box for messages', async () => {
  expect(await box(['Hi', line, '❯ ', line, '  auto mode on'], 2)).toEqual({ empty: true })
  expect(await box([line, '❯ \x1b[2mTry "fix the tests"\x1b[22m', line, ''], 2)).toEqual({ empty: true })
  expect(await box([line, '❯ first line', '  second line', line, ''], 2)).toEqual({ empty: false })
})

it('never takes something else for it', async () => {
  // A question, a permission, a menu, and a message above a question.
  expect(await box([line, '  Tea or coffee?', '  ❯ 1. Tea', '    2. Coffee', '', '  enter to select'], 3)).toBeUndefined()
  expect(await box([line, ' Bash command', ' Do you want to proceed?', ' ❯ 1. Yes', '   2. No', line], 2)).toBeUndefined()
  expect(await box(['▔'.repeat(40), '  Select model', '  ❯ 1. Default', ''], 1)).toBeUndefined()
  expect(await box([line, '❯ An earlier message', 'An answer', line, '  ❯ 1. Yes', ''], 1)).toBeUndefined()
  expect(await box(['❯ An earlier message', '  ❯ 1. Yes', line], 1)).toBeUndefined()
  expect(await box(['$ ', ''], 1)).toBeUndefined()
})

it('keeps control characters out of a paste', () => {
  expect(pasteable(' a\r\nb\x1b[201~\rc\x03 ')).toBe('a\nb[201~\nc')
  expect(pasteable('look at @src/a')).toBe('look at @src/a ')
})

it('enters a text in small parts, and all of it', () => {
  const text = 'One\n\n' + '🌱'.repeat(450) + '\nlast'
  const parts = pastes(text).split('\x1b[201~').slice(0, -1).map((p) => p.replace('\x1b[200~', ''))
  expect(parts.join('')).toBe(text)
  expect(parts.every((p) => [...p].length <= 201 && p.split('\n').length <= 2 && p.isWellFormed())).toBe(true)
})
