// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { addDays, currentDay } from '../calendar'
import type { TopicView } from '../api'

const { service, startNew } = vi.hoisted(() => ({
  startNew: vi.fn(),
  service: { Update: vi.fn(async () => {}), PlanNext: vi.fn(async () => {}), Harvest: vi.fn(async () => {}),
    DoneForToday: vi.fn(async () => ({ next: '2026-12-14', horizon: 'week' })), SuggestFirst: vi.fn(async () => '2026-12-15'),
  },
}))
vi.mock('../api', () => ({ TopicService: service, MeetingService: { List: async () => [] }, TranscriptService: {}, MinutesService: {} }))
// xterm.js needs a real browser.
vi.mock('../terminals.svelte', () => {
  const terminal = {
    running: false, started: false, exitCode: 0, busy: false, error: '', element: document.createElement('div'),
    mount() {}, fit() {}, focus() {}, sync: async () => {}, start: vi.fn(), startNew, stop: vi.fn(),
  }
  return { terminals: { get: () => terminal } }
})

import Harness from './TopicPanel.harness.svelte'

const topic = (p: Partial<TopicView>): TopicView => ({
  id: 'a', title: 'Fix the DNS', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none', helpers: 0,
  hasSession: false, lastUserActivityAt: 1, lastClaudeEventAt: 0, staleAfterMinutes: 0, next: '', late: false,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 1, updatedAt: 0, bud: false, minutesReady: false,
  size: 'sprout', vigor: 1, wilting: false, ...p,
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
  panel.show(topic({ id: 'b', hasSession: true }))
  flushSync()
  expect(button('Resume Claude session')).toBeDefined()
  click('New session…')
  expect(startNew).not.toHaveBeenCalled()
  click('Cancel')
  click('New session…')
  click('Start fresh')
  expect(startNew).toHaveBeenCalledOnce()
})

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
  panel.show(topic({ id: 'b', title: 'Taxes', hasSession: true }))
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
