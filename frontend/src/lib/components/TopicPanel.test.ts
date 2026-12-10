// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { TopicView } from '../api'

const { service } = vi.hoisted(() => ({
  service: { Update: vi.fn(async () => {}), Snooze: vi.fn(async () => {}), Harvest: vi.fn(async () => {}) },
}))
vi.mock('../api', () => ({ TopicService: service, MeetingService: { List: async () => [] }, TranscriptService: {}, MinutesService: {} }))
// xterm.js needs a real browser.
vi.mock('../terminals.svelte', () => {
  const terminal = {
    running: false, started: false, exitCode: 0, busy: false, error: '', element: document.createElement('div'),
    mount() {}, fit() {}, focus() {}, sync: async () => {}, start: vi.fn(), stop: vi.fn(),
  }
  return { terminals: { get: () => terminal } }
})

import Harness from './TopicPanel.harness.svelte'

const topic = (p: Partial<TopicView>): TopicView => ({
  id: 'a', title: 'Fix the DNS', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none',
  hasSession: false, lastUserActivityAt: 1, lastClaudeEventAt: 0, staleAfterMinutes: 0, dormantUntil: 0,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 1, updatedAt: 0, bud: false, minutesReady: false, dormant: false,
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
const title = () => document.querySelector<HTMLInputElement>('input[aria-label="Title"]')?.value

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

it('switches to another topic', () => {
  panel = open(topic({}))
  click('Pick a date…')
  panel.show(topic({ id: 'b', title: 'Taxes', hasSession: true }))
  flushSync()
  expect(title()).toBe('Taxes')
  expect(button('Resume Claude session')).toBeDefined()
  expect(button('Pick a date…')).toBeDefined() // the date being picked was for the other topic
})

it('snoozes until a chosen date', () => {
  panel = open(topic({}))
  click('Pick a date…')
  const input = document.querySelector<HTMLInputElement>('input[aria-label="Snooze until"]')!
  expect(input.value).toMatch(/T09:00$/)
  const pick = (value: string) => {
    input.value = value
    input.dispatchEvent(new Event('input', { bubbles: true }))
    click('Snooze')
  }
  pick('2020-01-01T09:00')
  expect(service.Snooze).not.toHaveBeenCalled()
  pick('2100-01-01T09:00')
  expect(service.Snooze).toHaveBeenCalledWith('a', new Date(2100, 0, 1, 9).getTime())
})
