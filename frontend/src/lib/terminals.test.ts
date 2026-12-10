// @vitest-environment jsdom
import { expect, it, vi } from 'vitest'

const { service } = vi.hoisted(() => {
  window.matchMedia = (() => ({ matches: false, addEventListener() {} })) as never
  const state = { exists: true, running: true, exitCode: 0, offset: 0, data: '' }
  return { service: { Open: vi.fn(async () => state), OpenNew: vi.fn(async () => state) } }
})
vi.mock('./api', () => ({ TerminalService: service, EVENT_TERM_DATA: 'data', EVENT_TERM_EXIT: 'exit' }))
vi.mock('@wailsio/runtime', () => ({ Browser: {}, Clipboard: {}, Events: { On: () => () => {} } }))

import { TopicTerminal } from './terminals.svelte'

it('starts again in the new folder only when Claude was running', async () => {
  const term = new TopicTerminal('a')
  await term.folderChanged(false)
  expect(service.Open).not.toHaveBeenCalled()
  await term.folderChanged(true)
  expect(service.Open).toHaveBeenCalledOnce()
  expect(term.running).toBe(true)
})

it('starts a new conversation, and stays usable when it cannot', async () => {
  const term = new TopicTerminal('b')
  service.OpenNew.mockRejectedValueOnce(new Error('no claude'))
  await term.startNew()
  expect([term.running, term.busy, term.error]).toEqual([false, false, 'Error: no claude'])
  await term.startNew()
  expect([term.running, term.error]).toEqual([true, ''])
})
