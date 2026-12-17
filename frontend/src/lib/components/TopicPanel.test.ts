// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { addDays, currentDay } from '../calendar'
import type { TopicView } from '../api'

const { service, startNew, start, focus, say, talk, dictation, openFile, decide, filesService, listeners, tabs } = vi.hoisted(() => ({
  listeners: new Map<string, (ev: { data: string }) => void>(),
  filesService: { List: vi.fn(async (_: string): Promise<unknown[]> => []), Open: vi.fn(async () => {}), Remove: vi.fn(async () => {}), Image: vi.fn(async () => 'data:image/png;base64,AA==') },
  startNew: vi.fn(),
  start: vi.fn(),
  tabs: { Sessions: vi.fn(async (_: string): Promise<unknown[]> => []), Add: vi.fn(async (_: string) => 's3'), Close: vi.fn(async (_: string) => {}) },
  focus: vi.fn(),
  decide: vi.fn(async () => {}),
  openFile: vi.fn(async () => {}),
  dictation: { Start: vi.fn(async () => {}), Stop: vi.fn(async () => 'from my voice'), Cancel: vi.fn(async () => {}) },
  say: vi.fn(async (_: string) => true),
  talk: { revision: 1, items: [] as unknown[], live: '', cut: false, unreadable: false, asks: [] as unknown[] },
  service: { Update: vi.fn(async () => {}), PlanNext: vi.fn(async () => {}), Harvest: vi.fn(async () => {}),
    DoneForToday: vi.fn(async () => ({ next: '2026-12-14', horizon: 'week' })), SuggestFirst: vi.fn(async () => '2026-12-15'),
    Cuttings: vi.fn(async (_: string): Promise<unknown[]> => []), AddCutting: vi.fn(async (..._: string[]) => ({})),
    UpdateCutting: vi.fn(async (..._: unknown[]) => ({})), DoneCutting: vi.fn(async (..._: unknown[]) => ({})), RemoveCutting: vi.fn(async (_: string) => {}),
  },
}))
vi.mock('@wailsio/runtime', () => ({ Browser: { OpenURL: vi.fn() }, Events: { On: (name: string, f: (ev: { data: string }) => void) => { listeners.set(name, f); return () => listeners.delete(name) } } }))
vi.mock('../api', () => ({ FilesService: filesService, DictationService: dictation, TerminalService: { ...tabs, Conversation: async () => ({ ...talk }), OpenFile: openFile, Decide: decide, Image: async () => 'data:image/png;base64,AA==' }, TopicService: service, MeetingService: { List: async () => [] }, TranscriptService: {}, MinutesService: {} }))
// xterm.js needs a real browser.
vi.mock('../terminals.svelte', () => {
  const terminal = {
    atPrompt: true, running: false, started: false, exitCode: 0, busy: false, error: '', element: document.createElement('div'),
    mount() {}, fit() {}, focus, sync: async () => {}, start, startNew, stop: vi.fn(), say, interrupt: vi.fn(() => true),
  }
  return { terminals: { get: () => terminal } }
})

import { terminals } from '../terminals.svelte'
import Harness from './TopicPanel.harness.svelte'

const topic = (p: Partial<TopicView>): TopicView => ({
  id: 'a', title: 'Fix the DNS', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none', helpers: 0,
  sessions: [], lastUserActivityAt: 1, lastClaudeEventAt: 0, staleAfterMinutes: 0, next: '', late: false,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 1, updatedAt: 0, bud: false, minutesReady: false,
  size: 'sprout', vigor: 1, wilting: false, cutting: null, openCuttings: 0,
  // A topic whose Claude works has a session.
  ...(p.claudeState && p.claudeState !== 'none' && !p.sessions ? { sessions: [{ id: p.id ?? 'a', claudeState: p.claudeState, helpers: p.helpers ?? 0 }] } : {}),
  ...p,
})

let panel: ReturnType<typeof open> | undefined

function open(t: TopicView) {
  const app = mount(Harness, { target: document.body, props: { initial: t } })
  flushSync()
  return app as typeof app & { show(t: TopicView): void }
}

const button = (label: string) =>
  [...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === label)
const click = (label: string) => {
  const b = button(label)
  if (!b) throw new Error(`no "${label}" button`)
  b.click()
  flushSync()
}
const title = () => document.querySelector<HTMLTextAreaElement>('[aria-label="Title"]')?.value

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
})
afterEach(async () => {
  if (panel) await unmount(panel)
  panel = undefined
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

it('opens on a topic, with its Claude session', () => {
  panel = open(topic({}))
  expect(title()).toBe('Fix the DNS')
  expect(button('Start Claude')).toBeDefined()
  expect(button('Harvest')).toBeDefined()
})

it('resumes the conversation or starts a new one, after a question', () => {
  panel = open(topic({}))
  expect(button('New session…')).toBeUndefined() // nothing to leave
  panel.show(topic({ id: 'b', sessions: [{ id: 'b', claudeState: 'none', helpers: 0 }] }))
  flushSync()
  expect(button('Resume Claude session')).toBeDefined()
  click('New session…')
  expect(startNew).not.toHaveBeenCalled()
  click('Cancel')
  click('New session…')
  click('Start fresh')
  expect(startNew).toHaveBeenCalledOnce()
})

it('shows the conversation, and never what Claude writes as a page', async () => {
  talk.items = [
    { kind: 'you', text: 'Why <b>?', steps: null },
    { kind: 'steps', text: '', steps: [{ tool: 'Bash', detail: 'ls', done: true, failed: false }] },
    { kind: 'claude', files: [{ path: '/w/report.pdf', name: 'report.pdf', kind: 'pdf', modified: 1 }, { path: '/w/p.png', name: 'p.png', kind: 'image', modified: 1 }], text: '**Because**\n\n<img src=x onerror=alert(1)>\n\n![p](https://example.com/p.png) [bad](javascript:alert(1)) [good](https://example.com)\n\n| a |\n|---|\n| `x<y` |', steps: null },
  ]
  talk.live = 'Still *writing*'
  const term = terminals.get('a')
  term.atPrompt = true
  term.running = true
  panel = open(topic({ claudeState: 'running', helpers: 2, sessions: [{ id: 'a', claudeState: 'running', helpers: 2 }] }))
  await settle()
  const list = document.querySelector('.talk')!
  expect(list.querySelector('.you')?.textContent).toBe('Why <b>?')
  expect(list.querySelector('summary')?.textContent).toBe('Ran 1 command')
  expect(list.querySelector('strong')?.textContent).toBe('Because')
  expect(list.querySelector('td code')?.textContent).toBe('x<y')
  expect(list.querySelector('em')?.textContent).toBe('writing')
  expect([...list.querySelectorAll('img')].map((i) => i.getAttribute('src'))).toEqual(['data:image/png;base64,AA==']) // only the topic's own, through the app
  expect([...list.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['https://example.com'])
  expect(list.textContent).toContain('Claude is working, with 2 helpers')
  list.querySelector<HTMLButtonElement>('.file .open')!.click()
  list.querySelector<HTMLButtonElement>('.file .reveal')!.click()
  expect(openFile.mock.calls).toEqual([['a', '/w/report.pdf', false], ['a', '/w/report.pdf', true]])

  const field = list.querySelector('textarea')!
  field.value = 'Go on'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  flushSync()
  say.mockResolvedValueOnce(false)
  click('Send')
  await settle()
  expect([field.value, list.textContent?.includes('Not sent')]).toEqual(['Go on', true]) // nothing is lost
  click('Send')
  await settle()
  expect(say).toHaveBeenLastCalledWith('Go on')
  expect([field.value, list.querySelector('.pending')?.textContent]).toEqual(['', 'Go on'])

  // Push to talk: held, the words land in the box; tapped, nothing is heard.
  const key = (type: string, init: KeyboardEventInit = {}) => window.dispatchEvent(new KeyboardEvent(type, { code: 'Space', key: ' ', altKey: true, ...init }))
  key('keydown')
  flushSync()
  expect(list.textContent).toContain('Listening')
  await new Promise((r) => setTimeout(r, 450))
  key('keyup')
  await settle()
  await settle()
  expect([dictation.Stop.mock.calls.length, field.value]).toEqual([1, 'from my voice'])
  key('keydown')
  key('keyup', { altKey: false })
  await settle()
  expect([dictation.Stop.mock.calls.length, dictation.Cancel.mock.calls.length, field.value]).toEqual([1, 1, 'from my voice'])
  field.value = ''
  field.dispatchEvent(new Event('input', { bubbles: true }))
  flushSync()

  // A permission is answered in the conversation: the terminal stays away.
  talk.revision = 2
  talk.asks = [{ id: 'k1', title: 'Claude wants to run a command', subject: 'mkdir x', detail: 'Make x', lines: [], more: 0 }]
  panel.show(topic({ claudeState: 'waiting_input' }))
  await wait(500)
  flushSync()
  expect(document.querySelector('.ask pre')?.textContent).toBe('mkdir x')
  click('Allow once') // too early: a click meant for something else
  expect(decide).not.toHaveBeenCalled()
  await wait(1000)
  flushSync()
  expect(document.querySelector('.talk.hidden')).toBeNull()
  click('Allow once')
  await settle()
  expect(decide).toHaveBeenLastCalledWith('a', 'k1', true)
  talk.revision = 3
  talk.asks = []
  await wait(450)

  // A question is answered in the terminal, which comes by itself, after a moment.
  panel.show(topic({ claudeState: 'running' }))
  flushSync()
  panel.show(topic({ claudeState: 'waiting_input' }))
  await wait(1000)
  flushSync()
  expect(document.querySelector('.talk.hidden')).not.toBeNull()
  expect(focus).not.toHaveBeenCalled() // Enter, meant for a message, would accept it
  click('Answer Claude')
  await settle()
  expect(focus).toHaveBeenCalled()
  // The first key is not the whole answer.
  term.atPrompt = false
  panel.show(topic({ claudeState: 'running' }))
  flushSync()
  expect(document.querySelector('.talk.hidden')).not.toBeNull()
  panel.show(topic({ claudeState: 'waiting_input' })) // another question
  await wait(1000)
  flushSync()
  term.atPrompt = true
  panel.show(topic({ claudeState: 'running' }))
  flushSync()
  expect(document.querySelector('.talk.hidden')).toBeNull()
  term.running = false
}, 15000)

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

const settle = async () => {
  await new Promise((r) => setTimeout(r))
  flushSync()
}
const next = () => document.querySelector<HTMLSelectElement>('select[aria-label="Next"]')!
const choose = (value: string) => {
  next().value = value
  next().dispatchEvent(new Event('change', { bubbles: true }))
  flushSync()
}

it('switches to another topic', () => {
  panel = open(topic({}))
  choose('pick')
  expect(next()).toBeNull()
  panel.show(topic({ id: 'b', title: 'Taxes', sessions: [{ id: 'b', claudeState: 'none', helpers: 0 }] }))
  flushSync()
  expect(title()).toBe('Taxes')
  expect(button('Resume Claude session')).toBeDefined()
  expect(next().value).toBe('today') // the day being picked was for the other topic
})

it('plans the next time', () => {
  panel = open(topic({ next: '2100-01-04', horizon: 'someday' }))
  expect(next().selectedOptions[0].textContent).toBe('Mon 4 Jan')
  const values = [...next().options].map((o) => o.value)
  expect(values).not.toContain('week') // only days, or someday
  expect(values).not.toContain('month')
  const tomorrow = addDays(currentDay(), 1)
  choose(tomorrow)
  expect(service.PlanNext).toHaveBeenLastCalledWith('a', tomorrow)
  choose('pick')
  const input = document.querySelector<HTMLInputElement>('input[aria-label="Next day"]')!
  expect(input.value).toBe('2100-01-04')
  input.value = '2100-02-01'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  flushSync()
  click('Set')
  expect(service.PlanNext).toHaveBeenLastCalledWith('a', '2100-02-01')
})

it('is done for today, and changes its mind', async () => {
  panel = open(topic({}))
  click('Done for today')
  await settle()
  panel.show(topic({ next: '2026-12-14', horizon: 'week' }))
  flushSync()
  expect(document.body.textContent).toContain('Next: Mon 14 Dec')
  click('Undo')
  expect(service.PlanNext).toHaveBeenLastCalledWith('a', 'today')
  await settle()
  panel.show(topic({}))
  flushSync()
  expect(button('Done for today')).toBeDefined()
})

it('leaves alone what is not for today', () => {
  panel = open(topic({ horizon: 'week' }))
  expect(next().selectedOptions[0].textContent).toBe('This week, no day yet')
  expect(button('Done for today')).toBeUndefined()
  panel.show(topic({ next: '2100-01-04', horizon: 'someday' }))
  flushSync()
  expect(button('Done for today')).toBeUndefined()
})

it('proposes a day to start when a due date is set', async () => {
  const due = async () => {
    const input = document.querySelector<HTMLInputElement>('input[type="date"]')!
    input.value = '2027-01-10'
    input.dispatchEvent(new Event('change', { bubbles: true }))
    await settle()
    await settle()
  }
  panel = open(topic({ horizon: 'today' }))
  await due()
  expect(service.Update).toHaveBeenLastCalledWith('a', { dueDate: '2027-01-10' })
  expect(service.SuggestFirst).not.toHaveBeenCalled() // already planned
  panel.show(topic({ id: 'b', horizon: 'month' }))
  flushSync()
  await due()
  click('Start on Tue 15 Dec')
  expect(service.PlanNext).toHaveBeenLastCalledWith('b', '2026-12-15')
})

it('keeps the files of the topic in a tab', async () => {
  const deck = { path: '/tmp/out/deck.pptx', name: 'deck.pptx', kind: 'slides', size: 52_000, modified: 1, addedAt: Date.now(), copied: true, tooLarge: false, gone: false, created: true }
  const draft = { path: '/w/draft.docx', name: 'draft.docx', kind: 'doc', size: 900, modified: 1, addedAt: Date.now(), copied: false, tooLarge: false, gone: true, created: false }
  filesService.List.mockResolvedValue([deck, draft])
  panel = open(topic({}))
  await settle()
  expect(filesService.List).toHaveBeenCalledWith('a')
  const tab = [...document.querySelectorAll<HTMLButtonElement>('[role=tab]')]
  expect(tab.map((t) => t.textContent)).toEqual(['Notes', 'Files2'])
  expect(document.querySelector('[aria-label=Notes]')).not.toBeNull()
  tab[1].click()
  flushSync()
  expect(document.querySelector('[aria-label=Notes]')).toBeNull()
  const items = [...document.querySelectorAll('.files li')]
  expect(items.map((li) => li.querySelector('.meta')?.textContent?.split(' · ')[0])).toEqual(['Kept by Greenhouse', 'No longer on disk'])
  items[0].querySelector<HTMLButtonElement>('.open')!.click()
  expect(filesService.Open).toHaveBeenLastCalledWith('a', deck.path, false)
  expect(items[1].querySelector<HTMLButtonElement>('.open')!.disabled).toBe(true)
  filesService.List.mockResolvedValue([draft])
  items[0].querySelector<HTMLButtonElement>('.remove')!.click()
  await settle()
  await settle()
  expect(filesService.Remove).toHaveBeenCalledWith('a', deck.path)
  expect(document.querySelectorAll('.files li').length).toBe(1)
  expect(document.querySelector('.files [role=status]')?.textContent).toBe('deck.pptx is in the Trash.')
  expect(document.querySelector('.files .remove')?.getAttribute('aria-label')).toBe('Remove draft.docx') // the user's: it stays
  // Claude made another one.
  filesService.List.mockResolvedValue([deck, draft])
  listeners.get('files:changed')!({ data: 'a' })
  await settle()
  expect(document.querySelectorAll('.files li').length).toBe(2)
  filesService.List.mockResolvedValue([])
})

it('shows the sessions of a topic in tabs', async () => {
  tabs.Sessions.mockResolvedValue([{ id: 'a', title: 'Check the records', resumable: true }, { id: 's2', title: '', resumable: false }])
  const two = [{ id: 'a', claudeState: 'idle', helpers: 0 }, { id: 's2', claudeState: 'waiting_input', helpers: 0 }]
  panel = open(topic({ claudeState: 'waiting_input', sessions: two }))
  await settle()
  const tab = () => [...document.querySelectorAll<HTMLButtonElement>('[aria-label="Sessions"] [role=tab]')]
  expect(tab().map((t) => t.textContent?.trim())).toEqual(['Check the records', 'Session 2'])
  expect(tab()[0].getAttribute('aria-selected')).toBe('true')
  expect(tab()[1].querySelector('.dot.waiting_input')).not.toBeNull()
  tab()[1].click()
  flushSync()
  expect(tab()[1].getAttribute('aria-selected')).toBe('true')
  // Claude waits there: closing asks first.
  document.querySelector<HTMLButtonElement>('[aria-label="Close Session 2"]')!.click()
  flushSync()
  expect(tabs.Close).not.toHaveBeenCalled()
  click('Close')
  await settle()
  expect(tabs.Close).toHaveBeenCalledWith('s2')
  // One more, started at once.
  document.querySelector<HTMLButtonElement>('[aria-label="New session"]')!.click()
  await settle()
  expect(tabs.Add).toHaveBeenCalledWith('a')
  expect(start).toHaveBeenCalledOnce()
  // A topic with one session has no tabs.
  panel.show(topic({ id: 'b', sessions: [] }))
  flushSync()
  expect(tab()).toEqual([])
})

it('keeps the cuttings of a topic', async () => {
  service.Cuttings.mockResolvedValue([
    { id: 'c1', topicId: 'a', title: 'Call the bank', next: '', due: '2100-01-08', done: false, now: false },
    { id: 'c2', topicId: 'a', title: 'Send the form', next: '', due: '', done: true, now: false },
  ])
  panel = open(topic({}))
  await settle()
  const list = document.querySelector('[aria-label="Cuttings"]')!
  expect(list.querySelector('h3')!.textContent).toBe('Cuttings1')
  expect([...list.querySelectorAll('li')].map((li) => li.textContent!.replace(/\s+/g, ' ').trim())).toEqual(['Call the bank due 8 Jan', 'Send the form'])
  // Add one with Enter.
  const field = document.querySelector<HTMLInputElement>('[aria-label="New cutting"]')!
  field.value = 'Ask Camille'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  field.form!.requestSubmit()
  await settle()
  expect(service.AddCutting).toHaveBeenCalledWith('a', 'Ask Camille', '', '')
  // Done, then a day for it.
  const box = document.querySelector<HTMLInputElement>('[aria-label="Done: Call the bank"]')!
  box.checked = true
  box.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  expect(service.DoneCutting).toHaveBeenCalledWith('c1', true)
  click('Call the bank due 8 Jan')
  click('Today')
  await settle()
  expect(service.UpdateCutting).toHaveBeenCalledWith('c1', { next: 'today' })
  click('Delete')
  await settle()
  expect(service.RemoveCutting).toHaveBeenCalledWith('c1')
})
