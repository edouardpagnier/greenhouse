// @vitest-environment jsdom
// Opens the real windows with a fake backend.
import { flushSync, mount, unmount, type Component } from 'svelte'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { GreenhouseInfo, MeetingInfo, MeetingState, SettingsView, TopicView } from '../lib/api'

const { backend, listeners, clipboard } = vi.hoisted(() => ({
  clipboard: { SetText: vi.fn(async (_: string) => {}) },
  listeners: new Map<string, (ev: { data?: unknown }) => void>(),
  backend: {
    TopicService: {
      Active: vi.fn(), Herbarium: vi.fn(async (): Promise<TopicView[]> => []), Tend: vi.fn(async () => {}),
      Plant: vi.fn(async () => ({ id: 'new' })), Update: vi.fn(async () => {}), Replant: vi.fn(async () => {}), PlanNext: vi.fn(async () => {}), DoneForToday: vi.fn(async () => {}), NewDay: vi.fn(async () => false), Harvest: vi.fn(async () => {}),
      Cuttings: vi.fn(async (_: string): Promise<unknown[]> => []), AddCutting: vi.fn(async (..._: string[]) => ({})), UpdateCutting: vi.fn(async () => ({})), DoneCutting: vi.fn(async () => ({})), RemoveCutting: vi.fn(async () => {}),
    },
    AppService: { OpenTopic: vi.fn(async () => {}), ShowingTopic: vi.fn(async () => {}), HideGardener: vi.fn(async () => {}) },
    UpdateService: {
      Status: vi.fn(async (): Promise<unknown> => ({ version: '0.1.0', latest: null, available: false, checkedAt: null, error: '', installing: '', installable: true, why: '' })),
      Check: vi.fn(async (): Promise<unknown> => ({ version: '0.1.0', latest: { version: '0.2.0', notes: '', page: 'https://github.com/x', date: '' }, available: true, checkedAt: '2026-12-15T10:00:00Z', error: '', installing: '', installable: true, why: '' })),
      Install: vi.fn(async () => {}), OpenRelease: vi.fn(async () => {}),
    },
    DictationService: { Start: vi.fn(async () => {}), Stop: vi.fn(async () => 'plante appeler la banque'), Cancel: vi.fn() },
    GardenerService: {
      Ask: vi.fn(async (_: string): Promise<unknown> => ({ id: 'r1', text: 'Planted.', changes: [{ text: 'Planted “Call the bank”', undoable: true }], harvest: [{ topicId: 'a', title: 'Fix the DNS' }], undone: false })),
      Undo: vi.fn(async (_: string): Promise<unknown> => ({ id: 'r1', text: 'Planted.', changes: [{ text: 'Planted “Call the bank”', undoable: true }], harvest: [], undone: true })),
      Harvest: vi.fn(async (_: string, __: string): Promise<unknown> => ({ id: 'r1', text: 'Planted.', changes: [{ text: 'Planted “Call the bank”', undoable: true }, { text: 'Harvested “Fix the DNS”', undoable: true }], harvest: [], undone: false })),
    },
    GreenhouseService: {
      List: vi.fn(), Choose: vi.fn(), Save: vi.fn(), Add: vi.fn(), Order: vi.fn(), Remove: vi.fn(), RemoveWithTopics: vi.fn(),
    },
    MeetingService: { State: vi.fn(), List: vi.fn(), Start: vi.fn(), Stop: vi.fn(async () => {}), Delete: vi.fn(async () => {}) },
    SearchService: { Find: vi.fn() },
    MinutesService: {
      State: vi.fn(async () => ({ meetingId: '', revision: 0 })), Write: vi.fn(async () => {}), Cancel: vi.fn(async () => {}),
      Open: vi.fn(), Save: vi.fn(async () => {}), Changed: vi.fn(async (_: string) => false), Undo: vi.fn(async (_: string) => {}),
    },
    TranscriptService: {
      State: vi.fn(), Options: vi.fn(), SaveChoice: vi.fn(async () => {}), Download: vi.fn(async () => {}),
      Transcribe: vi.fn(async () => {}), Cancel: vi.fn(async () => {}), Transcript: vi.fn(), Save: vi.fn(async () => {}),
    },
    SettingsService: { Get: vi.fn(), Status: vi.fn(), Save: vi.fn(), Defaults: vi.fn(), SetOpenAtLogin: vi.fn() },
    MorningService: {
      Today: vi.fn(async (_: string[]): Promise<unknown> => ({ day: '', greeting: '', lines: [], focus: null, closed: false })),
      Close: vi.fn(async () => {}),
      Focus: vi.fn(async (_: string[], __: string[]): Promise<unknown> => ({ topicId: 'b', why: 'It is quick.' })),
    },
  },
}))
vi.mock('../lib/api', () => ({
  ...backend,
  EVENT_TOPICS_CHANGED: 'topics', EVENT_MEETING_STATE: 'meeting', EVENT_TRANSCRIPTION: 'transcription', EVENT_MINUTES: 'minutes', EVENT_OPEN_TOPIC: 'open', EVENT_OPEN_SETTINGS: 'settings', EVENT_OPEN_SEARCH: 'search', EVENT_GARDENER_SHOWN: 'gshown', EVENT_GARDENER_SHORTCUT: 'gkey', EVENT_GARDENER_SAY: 'gsay', EVENT_UPDATE: 'update',
}))
vi.mock('@wailsio/runtime', () => ({
  Clipboard: clipboard,
  Window: { SetSize: vi.fn(async () => {}) },
  Events: {
    On: (name: string, fn: (ev: { data?: unknown }) => void) => {
      listeners.set(name, fn)
      return () => listeners.delete(name)
    },
  },
}))
vi.mock('../lib/terminals.svelte', () => {
  const terminal = { running: false, element: document.createElement('div'), mount() {}, fit() {}, sync: async () => {} }
  return { terminals: { get: () => terminal, retain() {} } }
})

import Main from './Main.svelte'
import Gardener from './Gardener.svelte'
import Tray from './Tray.svelte'
import { meeting } from '../lib/meeting.svelte'
import { addDays, currentDay } from '../lib/calendar'
import { planner } from '../lib/planner.svelte'
import { topics } from '../lib/topics.svelte'
import { morning } from '../lib/morning.svelte'

const topic: TopicView = {
  id: 'a', title: 'Fix the DNS', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none', helpers: 0,
  sessions: [], lastUserActivityAt: 1, lastClaudeEventAt: 0, staleAfterMinutes: 0, next: '', late: false,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 1, updatedAt: 0, bud: false, minutesReady: false,
  size: 'sprout', vigor: 1, wilting: false, cutting: null, openCuttings: 0,
}
const defaults: SettingsView = {
  name: '', reminders: true, doneAfterMinutes: 10, wiltToday: 120, wiltWeek: 1440, wiltMonth: 4320, wiltSomeday: 20160,
  quietHours: true, quietFrom: '22:00', quietTo: '08:00', shortcut: 'Alt+Shift+Space', claudeBinary: '', minutes: true, briefing: true, manager: true, review: true,
  checkUpdates: true,
}

const greenhouse = (id: string, name: string, color: string): GreenhouseInfo => ({
  id, name, color, ownSchedule: false, reminders: true, days: [0, 1, 2, 3, 4, 5, 6],
  quietHours: true, quietFrom: '22:00', quietTo: '08:00',
})
const home = greenhouse('g1', 'Home', 'leaf')
const work = greenhouse('g2', 'Work', 'frost')
let houses: { items: GreenhouseInfo[]; current: string; plantIn: string }

const idle: MeetingState = {
  recording: false, id: '', topicId: '', topicTitle: '', mode: '', elapsedMs: 0, micLevel: 0, systemLevel: 0,
  micSilent: false, systemSilent: false, failed: '', callSupported: true,
}
const untouched = { hasAudio: true, hasTranscript: false, engine: '', language: '', pending: false, needsDownload: false, failed: '', hasMinutes: false, minutesPending: false, minutesUnread: false, minutesFailed: '' }
const calm = { meetingId: '', step: '', progress: 0, revision: 0, downloadFailed: '' }
const options = {
  engines: { whisper: ['auto', 'fr', 'en'], system: ['fr', 'en'] }, downloadMB: 575,
  choice: { language: 'fr', engines: { auto: 'whisper', fr: 'system', en: 'whisper' }, allowDownload: false, keepAudio: false },
}
const live: MeetingState = { ...idle, recording: true, id: 'm1', topicId: 'a', topicTitle: 'Fix the DNS', mode: 'call', elapsedMs: 65_000, micLevel: 0.1 }

let saved: SettingsView
let app: Record<string, unknown> | undefined
let stop = () => {}

async function open(component: Component) {
  meeting.state = meeting.transcription = meeting.minutes = undefined
  meeting.error = ''
  planner.zoom = 'day'
  planner.decided = {}
  planner.moved = undefined
  planner.error = ''
  const stops = [topics.start(), meeting.start()]
  stop = () => stops.forEach((f) => f())
  app = mount(component, { target: document.body })
  await settle()
}
async function settle() {
  await new Promise((r) => setTimeout(r))
  flushSync()
}
const find = (label: string) =>
  [...document.querySelectorAll<HTMLElement>('button, input, select, textarea')].find(
    (b) => b.getAttribute('aria-label') === label || b.textContent?.trim() === label,
  )
async function click(label: string) {
  const b = find(label)
  if (!b) throw new Error(`no "${label}"`)
  b.click()
  await settle()
}
// Keys go to the page: in WebKit, clicking a button does not focus it.
async function press(init: KeyboardEventInit) {
  document.body.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }))
  await settle()
}
async function fill(label: string, value: string) {
  const input = find(label) as HTMLInputElement
  input.value = value
  input.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  saved = { ...defaults }
  houses = { items: [home], current: '', plantIn: 'g1' }
  backend.GreenhouseService.List.mockImplementation(async () => ({ ...houses }))
  backend.GreenhouseService.Choose.mockImplementation(async (id: string) => {
    houses.current = id
    if (id) houses.plantIn = id
  })
  backend.GreenhouseService.Save.mockImplementation(async (g: GreenhouseInfo) => {
    houses.items = houses.items.map((o) => (o.id === g.id ? g : o))
  })
  backend.TopicService.Active.mockResolvedValue([topic])
  backend.MeetingService.State.mockResolvedValue(idle)
  backend.TranscriptService.State.mockResolvedValue(calm)
  backend.TranscriptService.Options.mockResolvedValue(options)
  backend.MeetingService.List.mockResolvedValue([])
  backend.MeetingService.Start.mockResolvedValue('a')
  backend.SettingsService.Get.mockImplementation(async () => ({ ...saved }))
  backend.SettingsService.Status.mockResolvedValue({ notificationsAllowed: true, shortcutActive: true, openAtLogin: false })
  backend.SettingsService.Defaults.mockResolvedValue({ ...defaults })
  backend.SettingsService.Save.mockImplementation(async (v: SettingsView) => void (saved = v))
})
afterEach(async () => {
  stop()
  if (app) await unmount(app)
  app = undefined
  vi.clearAllMocks()
  vi.unstubAllGlobals()
})

it('opens a topic from the home screen and comes back', async () => {
  await open(Main)
  await openRow('Fix the DNS')
  expect(find('Start Claude')).toBeDefined()
  expect(backend.AppService.ShowingTopic).toHaveBeenLastCalledWith('a', 'a')
  await click('‹ Today')
  expect(find('Start Claude')).toBeUndefined()
  expect(backend.AppService.ShowingTopic).toHaveBeenLastCalledWith('', '')
})

it('opens a topic, then the settings, on request of the backend', async () => {
  await open(Main)
  listeners.get('open')!({ data: 'a' })
  await settle()
  expect(find('Start Claude')).toBeDefined()
  listeners.get('settings')!({})
  await settle()
  expect(find('Restore defaults')).toBeDefined()
  // The topic is no longer on screen: Claude finishing there leaves a bud.
  expect(backend.AppService.ShowingTopic).toHaveBeenLastCalledWith('', '')
})

it('saves settings as they change', async () => {
  await open(Main)
  await click('Settings')
  await fill('Today', '3')
  expect(saved.wiltToday).toBe(180)
  await fill('Unseen for', '25')
  expect(saved).toEqual({ ...defaults, wiltToday: 180, doneAfterMinutes: 25 })
  await click('Restore defaults')
  expect(saved).toEqual(defaults)
})

it('shows the version and installs a newer one', async () => {
  await open(Main)
  await click('Settings')
  expect(document.querySelector('.settings')!.textContent).toContain('Greenhouse 0.1.0')
  expect(document.querySelector('nav .dot')).toBeNull()
  await click('Check for updates')
  expect(document.querySelector('.settings')!.textContent).toContain('Version 0.2.0 is out.')
  await click('Install 0.2.0 and restart')
  expect(backend.UpdateService.Install).toHaveBeenCalled()
})

it('shows a dot on Settings when a new version is out', async () => {
  backend.UpdateService.Status.mockResolvedValueOnce({ version: '0.1.0', latest: { version: '0.2.0' }, available: true, installable: true })
  await open(Main)
  expect(document.querySelector('nav .dot')).not.toBeNull()
})

it('opens at login on request, and tells when macOS refuses', async () => {
  let login = false
  backend.SettingsService.Status.mockImplementation(async () => ({ notificationsAllowed: true, shortcutActive: true, openAtLogin: login }))
  backend.SettingsService.SetOpenAtLogin.mockImplementation(async (on: boolean) => void (login = on))
  await open(Main)
  await click('Settings')
  const box = () => document.querySelector<HTMLInputElement>('.settings input[type="checkbox"]')!
  expect(box().checked).toBe(false)
  box().click()
  await settle()
  expect([login, box().checked]).toEqual([true, true])
  backend.SettingsService.SetOpenAtLogin.mockRejectedValueOnce(new Error('allow it first'))
  box().click()
  await settle()
  expect(document.querySelector('[role="alert"]')!.textContent).toBe('allow it first')
  expect(box().checked).toBe(true)
})

it('records a shortcut', async () => {
  await open(Main)
  await click('Settings')
  expect(find('Shortcut')!.textContent).toContain('⌥⇧Space')
  await press({ key: 'p', code: 'KeyP', keyCode: 80, metaKey: true }) // not recording yet
  expect(saved.shortcut).toBe('Alt+Shift+Space')
  await click('Shortcut')
  await press({ key: 'Alt', code: 'AltLeft', keyCode: 18, altKey: true })
  await press({ key: 'π', code: 'KeyP', keyCode: 80, altKey: true, ctrlKey: true })
  expect(saved.shortcut).toBe('Ctrl+Alt+P')
  expect(find('Shortcut')!.textContent).toContain('⌃⌥P')
  await press({ key: 'k', code: 'KeyK', keyCode: 75, metaKey: true }) // over
  expect(saved.shortcut).toBe('Ctrl+Alt+P')
})

it('explains which keys a shortcut can use', async () => {
  await open(Main)
  await click('Settings')
  await click('Shortcut')
  await press({ key: 'ArrowUp', code: 'ArrowUp', keyCode: 38, metaKey: true })
  expect(document.querySelector('[role="alert"]')!.textContent).toContain('function key')
  await press({ key: 'Escape', code: 'Escape', keyCode: 27 })
  expect(find('Shortcut')!.textContent).toContain('⌥⇧Space')
  expect(backend.SettingsService.Save).not.toHaveBeenCalled()
})

it('shows why a setting is refused and keeps the saved value', async () => {
  await open(Main)
  await click('Settings')
  backend.SettingsService.Save.mockRejectedValueOnce(new Error('not like this'))
  await fill('Today', '0')
  expect(document.querySelector('[role="alert"]')!.textContent).toBe('not like this')
  expect((find('Today') as HTMLInputElement).value).toBe('2')
})

it('asks the gardener by voice, and undoes what it did', async () => {
  await open(Gardener)
  const field = find('Ask the gardener') as HTMLTextAreaElement
  // The shortcut opens it listening; pressed again, it sends what was said.
  listeners.get('gshown')!({ data: true })
  await settle()
  expect(backend.DictationService.Start).toHaveBeenCalled()
  expect(document.querySelector('.live')!.textContent).toContain('Listening')
  listeners.get('gkey')!({})
  await settle()
  await settle()
  expect(backend.GardenerService.Ask).toHaveBeenCalledWith('plante appeler la banque')
  expect(document.querySelector('.said')!.textContent).toBe('Planted.')
  expect(document.querySelector('ul')!.textContent).toBe('Planted “Call the bank”')
  // Harvesting is confirmed here.
  await click('Harvest')
  expect(backend.GardenerService.Harvest).toHaveBeenCalledWith('r1', 'a')
  await click('Undo')
  expect(backend.GardenerService.Undo).toHaveBeenCalledWith('r1')
  expect(find('Undo')).toBeUndefined()
  expect(document.querySelector('ul.undone')).not.toBeNull()
  // Typing works too; a failure keeps the request.
  backend.GardenerService.Ask.mockRejectedValueOnce(new Error('Claude took too long'))
  field.value = 'move taxes to tomorrow'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  expect(document.querySelector('[role="alert"]')!.textContent).toBe('Claude took too long')
  expect(field.value).toBe('move taxes to tomorrow')
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
  expect(backend.AppService.HideGardener).toHaveBeenCalled()
  // Typing while it listens stops the microphone.
  listeners.get('gshown')!({ data: true })
  await settle()
  field.value = 'p'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  expect(backend.DictationService.Cancel).toHaveBeenCalled()
})

const report: TopicView = { ...topic, id: 'b', title: 'Write the report', greenhouseId: 'g2' }
const openRow = async (title: string) => {
  ;[...document.querySelectorAll<HTMLElement>('li .title')].find((e) => e.textContent === title)!.click()
  await settle()
}
const titles = () => [...document.querySelectorAll('.home li .title')].map((e) => e.textContent!.trim())
it('shows the most urgent cutting under its topic', async () => {
  backend.TopicService.Active.mockResolvedValue([{ ...topic, cutting: { id: 'c', topicId: 'a', title: 'Call the bank', next: '', due: '2100-01-08', done: false, now: true }, openCuttings: 3 }])
  await open(Main)
  expect(document.querySelector('.home .cutting')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('↳ Call the bank due 8 Jan +2')
})

it('shows one greenhouse or all', async () => {
  houses.items = [home, work]
  backend.TopicService.Active.mockResolvedValue([topic, report])
  await open(Main)
  expect(titles()).toEqual(['Fix the DNS', 'Write the report'])
  await click('Work')
  expect(titles()).toEqual(['Write the report'])
  expect(backend.GreenhouseService.Choose).toHaveBeenLastCalledWith('g2')
  // A reminder opens a topic of another greenhouse.
  listeners.get('open')!({ data: 'a' })
  await settle()
  expect(find('Start Claude')).toBeDefined()
  await click('‹ Today')
  expect(titles()).toEqual(['Fix the DNS'])
  await click('All')
  expect(titles()).toHaveLength(2)
})

it('plants in the greenhouse chosen with the arrows', async () => {
  houses.items = [home, work]
  await open(Tray)
  const input = find('New topic title') as HTMLInputElement
  expect(document.querySelector('.target')!.textContent).toContain('Home')
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }))
  await settle()
  expect(document.querySelector('.target')!.textContent).toContain('Work')
  input.value = 'Call the client'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.form!.requestSubmit()
  await settle()
  expect(backend.TopicService.Plant).toHaveBeenCalledWith('g2', 'Call the client', 'today')
})

it('plants in the greenhouse on screen', async () => {
  houses = { items: [home, work], current: 'g2', plantIn: 'g1' }
  await open(Main)
  expect(document.querySelector('.target')).toBeNull()
  const input = find('New topic title') as HTMLInputElement
  input.value = 'Call the client'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.form!.requestSubmit()
  await settle()
  expect(backend.TopicService.Plant).toHaveBeenCalledWith('g2', 'Call the client', 'today')
})

it('edits greenhouses', async () => {
  await open(Main)
  await click('Add a greenhouse')
  expect(find('Delete…')).toBeUndefined() // the only one
  backend.GreenhouseService.Add.mockImplementation(async () => void (houses.items = [home, work]))
  const input = find('New greenhouse name') as HTMLInputElement
  input.value = 'Work'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.form!.requestSubmit()
  await settle()
  const section = () => document.querySelector<HTMLElement>('section[aria-label="Work"]')!
  const inWork = (label: string) =>
    [...section().querySelectorAll<HTMLElement>('button')].find((b) => b.textContent?.trim() === label || b.ariaLabel === label || b.getAttribute('aria-label') === label)!

  const schedule = section().querySelector<HTMLSelectElement>('select')!
  schedule.value = 'own'
  schedule.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  inWork('Sat').click()
  await settle()
  inWork('Sun').click()
  await settle()
  expect(houses.items[1]).toEqual({ ...work, ownSchedule: true, days: [1, 2, 3, 4, 5] })

  inWork('Move up').click()
  await settle()
  expect(backend.GreenhouseService.Order).toHaveBeenCalledWith(['g2', 'g1'])

  inWork('Delete…').click()
  await settle()
  expect(backend.GreenhouseService.Remove).not.toHaveBeenCalled()
  inWork('Delete greenhouse').click()
  await settle()
  expect(backend.GreenhouseService.Remove).toHaveBeenCalledWith('g2', 'g1')
})

it('moves the topics of a deleted greenhouse unless told otherwise', async () => {
  houses.items = [home, work]
  backend.TopicService.Active.mockResolvedValue([topic, report])
  await open(Main)
  await click('Edit')
  const section = document.querySelector<HTMLElement>('section[aria-label="Work"]')!
  const press = async (text: string) => {
    ;[...section.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!.click()
    await settle()
  }
  await press('Delete…')
  await press('Delete greenhouse')
  expect(backend.GreenhouseService.Remove).toHaveBeenCalledWith('g2', 'g1')

  await press('Delete…')
  section.querySelector<HTMLInputElement>('input[value="delete"]')!.click()
  await settle()
  expect(section.textContent).toContain('cannot be undone')
  await press('Keep')
  await press('Delete…') // starts again from the safe choice
  expect(section.textContent).not.toContain('cannot be undone')
  section.querySelector<HTMLInputElement>('input[value="delete"]')!.click()
  await settle()
  expect(backend.GreenhouseService.RemoveWithTopics).not.toHaveBeenCalled()
  await press('Delete greenhouse and 1 topic')
  expect(backend.GreenhouseService.RemoveWithTopics).toHaveBeenCalledWith('g2', 1)
})

it('always shows the greenhouse of a topic, and moves it', async () => {
  const update = vi.fn(async () => {})
  Object.assign(backend.TopicService, { Update: update })
  await open(Main)
  listeners.get('open')!({ data: 'a' })
  await settle()
  const picker = () => document.querySelector('.greenhouse .current')!
  expect(picker().textContent).toBe('Home') // alone: nothing to choose
  expect(picker().tagName).toBe('SPAN')
  houses.items = [home, work]
  listeners.get('topics')!({})
  await settle()
  ;(picker() as HTMLButtonElement).click()
  await settle()
  const item = [...document.querySelectorAll<HTMLButtonElement>('[role=menuitem]')]
  expect(item.map((b) => b.textContent)).toEqual([work.name])
  item[0].click()
  await settle()
  expect(update).toHaveBeenCalledWith('a', { greenhouseId: 'g2' })
})

it('records a meeting in a topic, after the reminder', async () => {
  await open(Main)
  listeners.get('open')!({ data: 'a' })
  await settle()
  await click('Record a meeting…')
  expect(document.body.textContent).toContain('make sure they agree')
  expect(backend.MeetingService.Start).not.toHaveBeenCalled()
  backend.MeetingService.Start.mockRejectedValueOnce(new Error('Greenhouse may not use the microphone'))
  await click('Record a call')
  expect(document.querySelector('[role=alert]')!.textContent).toContain('may not use the microphone')

  const m: MeetingInfo = { id: 'm1', mode: 'call', recording: true, startedAt: 1, durationMs: 0, ...untouched }
  backend.MeetingService.List.mockResolvedValue([m])
  await click('Record a call')
  expect(backend.MeetingService.Start).toHaveBeenLastCalledWith('a', 'call')
  listeners.get('meeting')!({ data: live })
  await settle()
  const bar = () => document.querySelector('[aria-label="Recording"]')
  expect(bar()!.textContent).toContain('1:05')
  expect((find('Record a meeting…') as HTMLButtonElement).disabled).toBe(true)
  await click('‹ Today') // still visible away from the topic
  expect(bar()).not.toBeNull()
  listeners.get('meeting')!({ data: { ...live, systemSilent: true } })
  await settle()
  expect(bar()!.textContent).toContain('Nothing heard from the Mac')
  await click('Stop')
  expect(backend.MeetingService.Stop).toHaveBeenLastCalledWith('') // the default language
  await click('Stop and transcribe in…')
  expect(bar()!.textContent).toMatch(/French · default\s*English\s*Detect it/)
  await click('English')
  expect(backend.MeetingService.Stop).toHaveBeenLastCalledWith('en')
  listeners.get('meeting')!({ data: { ...idle, failed: 'The recording stopped: disk full' } })
  await settle()
  expect(bar()).toBeNull()
  expect(document.body.textContent).toContain('disk full')
})

it('lists the meetings of a topic and confirms before deleting', async () => {
  const m: MeetingInfo = { id: 'm1', mode: 'room', recording: false, startedAt: 1, durationMs: 3_723_000, ...untouched }
  backend.MeetingService.List.mockResolvedValue([m])
  await open(Main)
  listeners.get('open')!({ data: 'a' })
  await settle()
  expect(document.body.textContent).toContain('1:02:03 · room')
  await click('Delete…')
  expect(backend.MeetingService.Delete).not.toHaveBeenCalled()
  backend.MeetingService.List.mockResolvedValue([])
  await click('Delete')
  expect(backend.MeetingService.Delete).toHaveBeenCalledWith('m1')
  expect(document.querySelector('[aria-label=Meetings]')).toBeNull()
})

it('shows the day from the menu bar', async () => {
  const tomorrow = addDays(currentDay(), 1)
  backend.TopicService.Active.mockResolvedValue([
    topic, { ...topic, id: 'b', title: 'Orion', minutesReady: true }, { ...topic, id: 'c', title: 'Trip', horizon: 'week', next: tomorrow },
    { ...topic, id: 'd', title: 'Taxes', horizon: 'week', next: addDays(tomorrow, 1) },
  ])
  await open(Tray)
  expect([...document.querySelectorAll('li .title')].map((e) => e.textContent)).toEqual(['Orion', 'Fix the DNS'])
  expect(document.querySelector('li')!.textContent).toContain('Minutes to read')
  expect(document.querySelector('footer p')!.textContent).toBe('Tomorrow: Trip')
})

it('records from the menu bar without a topic', async () => {
  backend.MeetingService.State.mockResolvedValue({ ...idle, callSupported: false })
  await open(Tray)
  await click('Record a meeting…')
  expect(find('Record a call')).toBeUndefined() // old macOS
  await click('Record the room')
  expect(backend.MeetingService.Start).toHaveBeenCalledWith('', 'room')
  listeners.get('meeting')!({ data: live })
  await settle()
  await openRow('Fix the DNS')
  expect(backend.AppService.OpenTopic).toHaveBeenCalledWith('a')
})

const recorded: MeetingInfo = {
  id: 'm1', mode: 'call', recording: false, startedAt: 1, durationMs: 60_000, ...untouched,
}
async function openMeetings(m: MeetingInfo) {
  backend.MeetingService.List.mockResolvedValue([m])
  await open(Main)
  listeners.get('open')!({ data: 'a' })
  await settle()
}
let revision = 0
const update = async (m: Partial<MeetingInfo>, t: object = {}) => {
  backend.MeetingService.List.mockResolvedValue([{ ...recorded, ...m }])
  listeners.get('transcription')!({ data: { ...calm, revision: ++revision, ...t } })
  await settle()
}

it('follows the transcription that comes after a recording', async () => {
  await openMeetings({ ...recorded, pending: true })
  expect(document.body.textContent).toContain('Waiting to be transcribed')
  expect(document.body.textContent).not.toContain('audio files')
  await update({ pending: true }, { meetingId: 'm1', step: 'transcribing', progress: 0.42 })
  expect(document.body.textContent).toContain('Transcribing, 42%')
  expect(find('Transcribe')).toBeUndefined()
  await click('Cancel')
  expect(backend.TranscriptService.Cancel).toHaveBeenCalledWith('m1')
  await update({ failed: 'no speech was found' })
  expect(document.querySelector('[role=alert]')!.textContent).toContain('no speech')
  await click('Try again')
  expect(backend.TranscriptService.Transcribe).toHaveBeenLastCalledWith('m1', '')
  await update({})
  await click('Transcribe in…')
  await click('English')
  expect(backend.TranscriptService.Transcribe).toHaveBeenLastCalledWith('m1', 'en')
  await update({ pending: true, needsDownload: true })
  expect(backend.TranscriptService.Download).not.toHaveBeenCalled()
  await click('Download and transcribe')
  expect(backend.TranscriptService.Download).toHaveBeenCalled()
  await update({ hasTranscript: true, hasAudio: false, engine: 'whisper' })
  expect(find('Transcript')).toBeDefined()
  expect(find('Transcribe')).toBeUndefined()
})

it('sets how meetings are transcribed', async () => {
  await open(Main)
  await click('Settings')
  await fill('Meeting language', 'auto')
  expect(backend.TranscriptService.SaveChoice).toHaveBeenLastCalledWith({ ...options.choice, language: 'auto' })
  await fill('English with', 'system')
  expect(backend.TranscriptService.SaveChoice).toHaveBeenLastCalledWith({
    ...options.choice, engines: { ...options.choice.engines, en: 'system' },
  })
  document.body.querySelectorAll('label').forEach((l) => l.textContent!.includes('Keep the audio') && l.querySelector('input')!.click())
  await settle()
  expect(backend.TranscriptService.SaveChoice).toHaveBeenLastCalledWith({ ...options.choice, keepAudio: true })
  await click('Download (575 MB)')
  expect(backend.TranscriptService.Download).toHaveBeenCalled()
  expect(document.body.textContent).toContain('Each transcript is sent to Anthropic')
})

it('shows, edits and copies a transcript', async () => {
  backend.TranscriptService.Transcript.mockResolvedValue([
    { speaker: 'others', startMs: 0, text: 'Shall we start?' },
    { speaker: 'me', startMs: 65_000, text: 'Yes.' },
  ])
  await openMeetings({ ...recorded, hasTranscript: true, engine: 'whisper', language: 'en' })
  await click('Transcript')
  expect(find('Start Claude')).toBeDefined() // side by side
  await click('Copy all')
  expect(clipboard.SetText).toHaveBeenCalledWith('[0:00] Others: Shall we start?\n\n[1:05] You: Yes.')
  const edit = async (at: string, text: string) => {
    const area = document.querySelector<HTMLTextAreaElement>(`textarea[aria-label="Paragraph at ${at}"]`)!
    area.value = text
    area.dispatchEvent(new Event('change', { bubbles: true }))
    await settle()
  }
  await edit('1:05', 'Yes, go ahead.')
  await click('Others') // it was the user
  expect(backend.TranscriptService.Save).toHaveBeenLastCalledWith('m1', [
    { speaker: 'me', startMs: 0, text: 'Shall we start?' }, { speaker: 'me', startMs: 65_000, text: 'Yes, go ahead.' },
  ])
  await edit('0:00', ' ')
  expect(backend.TranscriptService.Save).toHaveBeenLastCalledWith('m1', [{ speaker: 'me', startMs: 65_000, text: 'Yes, go ahead.' }])
  await click('Close')
  expect(find('Transcript')).toBeDefined()
})

it('follows, edits, copies and plants the minutes of a meeting', async () => {
  const done = { ...recorded, startedAt: new Date(2026, 11, 10, 9).getTime(), hasTranscript: true, hasAudio: false, engine: 'system', language: 'fr' }
  const tell = async (m: Partial<MeetingInfo>, meetingId = '') => {
    backend.MeetingService.List.mockResolvedValue([{ ...done, ...m }])
    listeners.get('minutes')!({ data: { meetingId, revision: ++revision } })
    await settle()
  }
  await openMeetings({ ...done, minutesPending: true })
  await tell({ minutesPending: true }, 'm1')
  expect(document.body.textContent).toContain('Claude is writing the minutes…')
  await click('Cancel')
  expect(backend.MinutesService.Cancel).toHaveBeenCalledWith('m1')
  await tell({ minutesFailed: 'Claude Code: Not logged in' })
  expect(document.querySelector('[role=alert]')!.textContent).toContain('Not logged in')
  await click('Try the minutes again')
  expect(backend.MinutesService.Write).toHaveBeenCalledWith('m1')

  const action = { task: 'Envoyer le bon', owner: 'Camille', due: '2026-12-11', planted: false }
  backend.MinutesService.Open.mockResolvedValue({ participants: ['Robin', 'Camille'], summary: 'Le budget.', decisions: ['12 000 euros.'], actions: [action] })
  await tell({ hasMinutes: true, minutesUnread: true })
  expect(find('Minutes')!.className).toContain('unread')
  await click('Minutes')
  expect(find('Start Claude')).toBeDefined()
  await click('Copy all')
  expect(clipboard.SetText).toHaveBeenLastCalledWith(
    '# Réunion du 10 décembre 2026\n\nParticipants : Robin, Camille\n\nLe budget.\n\n## Décisions\n\n- 12 000 euros.\n\n## Actions\n\n- Envoyer le bon (Camille, pour le 11 décembre 2026)\n',
  )
  expect(document.querySelector('.minutes [role=status]')).toBeNull()
  // Claude changes them from the session: they show again, with Undo.
  backend.MinutesService.Open.mockResolvedValueOnce({ participants: ['Robin', 'Camille'], summary: 'Le budget, voté.', decisions: ['12 000 euros.'], actions: [action] })
  backend.MinutesService.Changed.mockResolvedValueOnce(true)
  listeners.get('minutes:edited')!({ data: 'other' })
  await settle()
  expect(document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Summary"]')!.value).toBe('Le budget.')
  listeners.get('minutes:edited')!({ data: 'm1' })
  await settle()
  await settle()
  expect(document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Summary"]')!.value).toBe('Le budget, voté.')
  expect(document.querySelector('.minutes [role=status]')!.textContent).toContain('Claude changed these minutes.')
  await click('Undo')
  await settle()
  expect(backend.MinutesService.Undo).toHaveBeenCalledWith('m1')
  expect(document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Summary"]')!.value).toBe('Le budget.')
  expect(document.querySelector('.minutes [role=status]')).toBeNull()
  // An action becomes a cutting of the topic, or a topic of its own.
  expect(find('New topic from action 1')).toBeDefined()
  await click('Plant action 1')
  expect(backend.TopicService.AddCutting).toHaveBeenLastCalledWith('a', 'Envoyer le bon (Camille)', '', '2026-12-11')
  expect(backend.TopicService.Plant).not.toHaveBeenCalledWith('g1', 'Envoyer le bon', 'week')
  expect(find('Plant action 1')).toBeUndefined()
  const planted = { ...action, planted: true }
  const people = document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Participants"]')!
  people.value = 'Robin, Camille,  Sam '
  people.dispatchEvent(new Event('change', { bubbles: true }))
  await click('Add a decision')
  const area = document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Decision 1"]')!
  area.value = ''
  area.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  expect(backend.MinutesService.Save).toHaveBeenLastCalledWith('m1', { participants: ['Robin', 'Camille', 'Sam'], summary: 'Le budget.', decisions: [], actions: [planted] })
  backend.MinutesService.Write.mockClear()
  await click('Write again…')
  expect(backend.MinutesService.Write).not.toHaveBeenCalled()
  await click('Replace')
  expect(backend.MinutesService.Write).toHaveBeenCalledWith('m1')
  expect(find('Copy all')).toBeUndefined() // back to the meetings
})

it('searches everywhere and opens what it found', async () => {
  Element.prototype.scrollIntoView = vi.fn() // not in jsdom
  const old: TopicView = { ...topic, id: 'h', title: 'Old budget', status: 'harvested', harvestedAt: 1, notes: 'The budget of 2025' }
  backend.TopicService.Herbarium.mockResolvedValue([old])
  const part = (text: string, hit = false) => ({ text, hit })
  const hit = { in: 'transcript', meetingId: 'm1', startedAt: 1, segment: 1, startMs: 65_000, excerpt: [part('The '), part('budget', true)] }
  backend.SearchService.Find.mockResolvedValue([
    { topicId: 'a', greenhouseId: 'g1', harvested: false, title: [part('Fix the DNS')], hits: [hit] },
    { topicId: 'h', greenhouseId: 'g1', harvested: true, title: [part('Old '), part('budget', true)], hits: [] },
  ])
  backend.MeetingService.List.mockResolvedValue([{ ...recorded, hasTranscript: true, engine: 'system', language: 'en' }])
  backend.TranscriptService.Transcript.mockResolvedValue([
    { speaker: 'others', startMs: 0, text: 'Hello.' }, { speaker: 'me', startMs: 65_000, text: 'The budget' },
  ])
  await open(Main)
  listeners.get('search')!({})
  await settle()
  const field = document.querySelector<HTMLInputElement>('input[aria-label="Search"]')!
  expect(document.activeElement).toBe(field)
  field.value = 'budget'
  field.dispatchEvent(new Event('input', { bubbles: true }))
  field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })) // without waiting
  await settle()
  await settle()
  expect(backend.SearchService.Find).toHaveBeenCalledExactlyOnceWith('budget')
  expect(backend.TopicService.Tend).toHaveBeenCalledWith('a')
  expect(document.querySelector('.segment.found textarea')).toHaveProperty('value', 'The budget')

  await click('Search') // the results are still there
  expect([...document.querySelectorAll('mark')].map((m) => m.textContent)).toEqual(['budget', 'budget'])
  backend.TopicService.Tend.mockClear()
  ;[...document.querySelectorAll<HTMLElement>('.results .title')][1].click()
  await settle()
  expect(document.querySelector<HTMLTextAreaElement>('[aria-label="Title"]')).toMatchObject({ value: 'Old budget', readOnly: true })
  expect(backend.TopicService.Tend).not.toHaveBeenCalled()
  expect(find('Start Claude')).toBeUndefined()
  expect(find('Record a meeting…')).toBeUndefined()
  expect(find('Transcript')).toBeDefined()
  await click('Replant')
  expect(backend.TopicService.Replant).toHaveBeenCalledWith('h')
  backend.TopicService.Herbarium.mockResolvedValue([])
})

it('starts the day on its topics, unless the user is busy', async () => {
  const focused = vi.spyOn(document, 'hasFocus').mockReturnValue(false)
  const wait = () => new Promise((r) => setTimeout(r, 350)).then(settle)
  const front = async () => {
    const later = vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 1000)
    window.dispatchEvent(new Event('focus'))
    later.mockRestore()
  }
  await open(Main)
  expect(backend.TopicService.NewDay).not.toHaveBeenCalled() // hidden
  await click('Settings')
  focused.mockReturnValue(true)
  backend.TopicService.NewDay.mockResolvedValue(true)
  await front()
  listeners.get('open')!({ data: 'a' }) // from a reminder
  await wait()
  expect(find('Start Claude')).toBeDefined()

  planner.zoom = 'month'
  await front()
  await wait()
  expect(document.querySelector('.home.day')).not.toBeNull()
  backend.TopicService.NewDay.mockResolvedValue(false)
  focused.mockRestore()
})

it('goes back to the day when the window stayed in front overnight', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'], now: new Date(2026, 11, 10, 23, 0) })
  const focused = vi.spyOn(document, 'hasFocus').mockReturnValue(true)
  const at = async (day: number, hour: number, minute = 0) => {
    vi.setSystemTime(new Date(2026, 11, day, hour, minute))
    vi.advanceTimersByTime(5000)
    await new Promise((r) => setTimeout(r, 350))
    await settle()
  }
  try {
    await open(Main)
    await new Promise((r) => setTimeout(r, 20))
    backend.TopicService.NewDay.mockResolvedValue(true)
    const topicOpen = () => find('Start Claude') !== undefined
    listeners.get('open')!({ data: 'a' })
    await settle()
    await at(11, 3, 50) // still the same day
    expect(topicOpen()).toBe(true)
    await at(11, 8)
    expect(topicOpen()).toBe(false)

    listeners.get('open')!({ data: 'a' })
    await settle()
    await at(11, 12) // once a day
    expect(topicOpen()).toBe(true)

    vi.setSystemTime(new Date(2026, 11, 12, 8))
    await press({ key: 'x' }) // already at work
    await at(12, 8, 30)
    expect(topicOpen()).toBe(true)
  } finally {
    backend.TopicService.NewDay.mockResolvedValue(false)
    focused.mockRestore()
    vi.useRealTimers()
  }
})

// The backend, as far as planning goes.
function growing(ts: TopicView[]) {
  let active = ts
  let harvested: TopicView[] = []
  const today = currentDay()
  const set = (id: string, p: Partial<TopicView>) => {
    active = active.map((t) => (t.id === id ? { ...t, ...p } : t))
    listeners.get('topics')!({})
  }
  backend.TopicService.Active.mockImplementation(async () => active)
  backend.TopicService.Herbarium.mockImplementation(async () => harvested)
  const plan = async (id: string, next: string) => {
    const day = /^\d/.test(next) && next !== today
    set(id, day ? { next, horizon: next < addDays(today, 7) ? 'week' : 'month' } : { next: '', horizon: next === today ? 'today' : next })
  }
  ;(backend.TopicService.PlanNext as ReturnType<typeof vi.fn>).mockImplementation(plan)
  ;(backend.TopicService.DoneForToday as ReturnType<typeof vi.fn>).mockImplementation((id: string) => plan(id, addDays(today, 4)))
  ;(backend.TopicService.Harvest as ReturnType<typeof vi.fn>).mockImplementation(async (id: string) => {
    harvested = active.filter((t) => t.id === id).map((t) => ({ ...t, status: 'harvested' }))
    active = active.filter((t) => t.id !== id)
    listeners.get('topics')!({})
  })
  ;(backend.TopicService.Replant as ReturnType<typeof vi.fn>).mockImplementation(async () => {
    active = [...active, ...harvested.map((t) => ({ ...t, status: 'active' }))]
    harvested = []
    listeners.get('topics')!({})
  })
}
const section = (label: string) => document.querySelector<HTMLElement>(`[aria-label="${label}"]`)!
const row = (title: string) => [...document.querySelectorAll<HTMLElement>('.home ul[data-drop] > li')].find((l) => l.textContent!.includes(title))
const inRow = async (title: string, label: string) => {
  ;[...row(title)!.querySelectorAll('button')].find((b) => b.textContent === label)!.click()
  await settle()
  await settle()
}

it('deals with the topics of the day', async () => {
  growing([
    { ...topic, claudeState: 'waiting_input', bud: true, dueDate: '2020-01-01' }, { ...topic, id: 'b', title: 'Call the bank', late: true },
    { ...topic, id: 'c', title: 'Orion', minutesReady: true, bud: true }, { ...topic, id: 'd', title: 'Taxes', horizon: 'month' },
  ])
  await open(Main)
  const summary = () => document.querySelector('.summary span')!.textContent
  expect(summary()).toBe('3 topics for today, 2 waiting for you.')
  expect(row('Fix the DNS')!.textContent).toMatch(/Claude has a question.*was due 1 Jan/)
  expect(row('Call the bank')!.textContent).toContain('Left from an earlier day')
  expect(section('Within a month').textContent).toContain('Taxes')
  const flag = row('Fix the DNS')!.querySelector<HTMLElement>('.flag')!
  flag.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true, button: 0 }))
  window.dispatchEvent(new MouseEvent('pointermove', { clientX: 60 }))
  flushSync()
  expect(document.querySelector('.ghost-plant')).toBeNull() // only the plant is dragged
  flag.click() // the rest of the row opens the topic
  await settle()
  expect(find('Start Claude')).toBeDefined()
  await click('‹ Today')

  await inRow('Call the bank', 'Done for today')
  expect(summary()).toBe('2 topics for today, 2 waiting for you.')
  expect(row('Call the bank')!.textContent).toContain('Next: ')
  const next = row('Call the bank')!.querySelector('select')!
  next.value = 'someday'
  next.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
  await settle()
  expect(row('Call the bank')!.textContent).toContain('Next: Someday')
  await inRow('Call the bank', 'Undo')
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('b', 'today')
  expect(summary()).toBe('3 topics for today, 2 waiting for you.')

  await inRow('Fix the DNS', 'Harvest')
  expect(row('Fix the DNS')!.textContent).toContain('Harvested')
  await inRow('Fix the DNS', 'Undo')
  expect(backend.TopicService.Replant).toHaveBeenCalledWith('a')
  expect(row('Fix the DNS')!.textContent).toContain('Claude has a question')

  backend.MeetingService.List.mockResolvedValue([{ id: 'm1', mode: 'call', recording: false, startedAt: 1, durationMs: 1, ...untouched, hasMinutes: true, minutesUnread: true }])
  backend.MinutesService.Open.mockResolvedValue({ summary: 'We launch in March.', decisions: [], actions: [] })
  await inRow('Orion', 'Read')
  await settle()
  expect(backend.MinutesService.Open).toHaveBeenCalledWith('m1')
})

async function dragTo(from: HTMLElement, to: HTMLElement, end = 'pointerup') {
  const fire = (target: EventTarget, type: string, x: number) =>
    target.dispatchEvent(Object.assign(new MouseEvent(type, { bubbles: true, cancelable: true, button: 0, clientX: x, clientY: 0 }), { pointerId: 1 }))
  document.elementFromPoint = () => to
  fire(from, 'pointerdown', 0)
  fire(window, 'pointermove', 3)
  flushSync()
  expect(document.querySelector('.ghost-plant')).toBeNull() // not a drag yet
  fire(window, 'pointermove', 50)
  flushSync()
  expect(document.querySelector('.ghost-plant')).not.toBeNull()
  if (end === 'Escape') await press({ key: 'Escape' })
  fire(window, 'pointerup', 50)
  from.click() // as browsers do when both ends are in the same element
  await settle()
  await settle()
  expect(document.querySelector('.ghost-plant')).toBeNull()
}

it('zooms out, and moves plants from one day to another', async () => {
  const today = currentDay()
  const [tomorrow, later] = [addDays(today, 1), addDays(today, 3)]
  growing([topic, { ...topic, id: 'b', title: 'Trip', horizon: 'week', next: tomorrow, dueDate: later }, { ...topic, id: 'c', title: 'Hiring', horizon: 'week' }])
  await open(Main)
  await press({ code: 'Digit2', metaKey: true })
  const day = (d: string) => document.querySelector<HTMLElement>(`[data-drop="${d}"]`)!
  expect(document.querySelector('.home.week')).not.toBeNull()
  expect(day(tomorrow).textContent).toContain('Trip')
  expect(day(later).querySelector('.flag')!.textContent).toContain('Trip') // its deadline
  expect(section('No day yet').textContent).toContain('Hiring')

  await dragTo(day(tomorrow).querySelector('.card')!, day(addDays(today, 2)))
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('b', addDays(today, 2))
  expect(day(addDays(today, 2)).textContent).toContain('Trip')
  expect(document.querySelector('.home')).not.toBeNull() // the click did not open it
  await click('Undo')
  expect(day(tomorrow).textContent).toContain('Trip')

  backend.TopicService.PlanNext.mockClear()
  await dragTo(day(tomorrow).querySelector('.card')!, day(later), 'Escape')
  await dragTo(day(today).querySelector('.card')!, day(today))
  expect(backend.TopicService.PlanNext).not.toHaveBeenCalled()

  await click('Month')
  expect(document.querySelectorAll('.month li[aria-label]')).toHaveLength(35)
  await dragTo(section('No day yet').querySelector('button')!, section('Someday'))
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('c', 'someday')
  expect(section('Someday').textContent).toContain('Hiring')
  await new Promise((r) => setTimeout(r, 5))
  section('Someday').querySelector('button')!.click() // a plain click opens
  await settle()
  expect(backend.AppService.ShowingTopic).toHaveBeenLastCalledWith('c', 'c')
  await click('‹ Month')
  await click('Today')
  expect(document.querySelector('.home.day')).not.toBeNull()
})

it('asks for a day when a plant is left for this week or this month', async () => {
  const today = currentDay()
  growing([topic, { ...topic, id: 'b', title: 'Hiring', horizon: 'week' }])
  backend.TopicService.PlanNext.mockClear()
  await open(Main)
  const ask = () => document.querySelector<HTMLElement>('[role=dialog]')
  const answers = () => [...ask()!.querySelectorAll<HTMLElement>('.days button')]
  const dns = () => row('Fix the DNS')!.querySelector<HTMLElement>('.plant')!

  await dragTo(dns(), section('This week'))
  expect(ask()!.textContent).toContain('When will you work on it?')
  expect(answers()).toHaveLength(6)
  expect(backend.TopicService.PlanNext).not.toHaveBeenCalled()
  await press({ key: 'Escape' }) // it stays where it was
  expect(ask()).toBeNull()
  expect(row('Fix the DNS')).toBeDefined()

  await dragTo(dns(), section('This week'))
  await new Promise((r) => setTimeout(r, 5))
  answers()[0].click()
  await settle()
  await settle()
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('a', addDays(today, 1))
  expect(ask()).toBeNull()
  await click('Undo')
  await settle()
  await dragTo(dns(), section('Within a month'))
  await new Promise((r) => setTimeout(r, 5))
  expect(answers()[1].textContent).toContain('In 2 weeks')
  answers()[1].click()
  await settle()
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('a', addDays(today, 14))

  // Those left without a day before can be given one.
  section('This week').querySelector<HTMLElement>('.choose')!.click()
  await settle()
  answers()[2].click()
  await settle()
  await settle()
  expect(backend.TopicService.PlanNext).toHaveBeenLastCalledWith('b', addDays(today, 3))
  expect(document.querySelector('.choose')).toBeNull()
})

it('leaves alone the greenhouses that are off today', async () => {
  const closed = { ...work, ownSchedule: true, days: [] }
  houses.items = [home, closed]
  backend.TopicService.Active.mockResolvedValue([topic, { ...topic, id: 'b', title: 'Report', greenhouseId: 'g2' }])
  await open(Main)
  expect(row('Report')).toBeUndefined()
  expect(section('Day off').textContent).toContain('Report')
  await click('Work')
  expect(row('Report')).toBeDefined()
})

it('starts the day with what Claude noticed, and the topic to tackle now', async () => {
  const day = currentDay()
  backend.MorningService.Today.mockResolvedValue({
    day, greeting: 'A short day.', closed: false,
    lines: [{ topicId: 'a', text: 'Claude has a <b>question</b> on the DNS.' }, { topicId: 'gone', text: 'A topic since harvested.' }],
    focus: { topicId: 'c', why: 'Its minutes are ready.' },
  })
  growing([
    { ...topic, claudeState: 'waiting_input', bud: true }, { ...topic, id: 'b', title: 'Call the bank' },
    { ...topic, id: 'c', title: 'Orion', minutesReady: true, bud: true, horizon: 'week', next: addDays(day, 3) }, { ...topic, id: 'd', title: 'Taxes', horizon: 'month' },
  ])
  await open(Main)
  morning.reset() // as on a new day: the topics are those of this test
  backend.MorningService.Today.mockClear()
  listeners.get('topics')!({})
  await settle()
  await settle()
  const ids = backend.MorningService.Today.mock.calls[0][0]
  expect([...ids].sort()).toEqual(['a', 'b', 'c']) // the day, and what waits for the user
  const band = section('Your day')
  expect(band.querySelector('.greeting')!.textContent).toBe('A short day.')
  expect([...band.querySelectorAll('.line')].map((l) => l.textContent)).toEqual(['Claude has a <b>question</b> on the DNS.']) // plain text
  expect(band.querySelector('.focus .title')!.textContent).toBe('Orion')
  await click('Something else')
  await settle()
  expect(backend.MorningService.Focus).toHaveBeenLastCalledWith(ids, ['c'])
  expect(section('Your day').querySelector('.focus .title')!.textContent).toBe('Call the bank')
  ;[...band.querySelectorAll<HTMLButtonElement>('.line')][0].click()
  await settle()
  expect(find('Start Claude')).toBeDefined()
  await click('‹ Today')
  expect(backend.MorningService.Today).toHaveBeenCalledTimes(1) // once a day
  section('Your day').querySelector<HTMLButtonElement>('[aria-label="Close the start of the day"]')!.click()
  await settle()
  expect(backend.MorningService.Close).toHaveBeenCalled()
  expect(document.querySelector('.band .greeting')).toBeNull()
  expect(section('Your day').querySelector('.focus .title')!.textContent).toBe('Call the bank') // asked for: it stays
  await click('Not now')
  expect(document.querySelector('[aria-label="Your day"]')).toBeNull()
  // The button asks again.
  await click('Focus')
  await settle()
  expect(backend.MorningService.Focus).toHaveBeenLastCalledWith(ids, ['c'])
  expect(section('Your day').querySelector('.focus .title')!.textContent).toBe('Call the bank')
  morning.reset()
  backend.MorningService.Today.mockResolvedValue({ day: '', greeting: '', lines: [], focus: null, closed: false })
})
