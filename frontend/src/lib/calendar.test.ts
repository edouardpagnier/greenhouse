import { describe, expect, it } from 'vitest'
import type { TopicView } from './api'
import { addDays, currentDay, isWeekend, layout, monthOf, weekOf, type Zoom } from './calendar'

const today = '2026-12-10' // a Thursday
const topic = (id: string, p: Partial<TopicView>): TopicView => ({
  id, title: id, notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none', helpers: 0, sessions: [],
  lastUserActivityAt: 0, lastClaudeEventAt: 0, staleAfterMinutes: 0, next: '', late: false, greenhouseId: 'g1', status: 'active',
  harvestedAt: 0, createdAt: 0, updatedAt: 0, bud: false, minutesReady: false, size: 'sprout', vigor: 1, wilting: false, cutting: null, openCuttings: 0, ...p,
})
const all = [
  topic('now', { dueDate: '2026-12-01' }),
  topic('back', { next: '2026-12-21', dueDate: '2026-12-12' }), // back before its day
  topic('monday', { horizon: 'week', next: '2026-12-14', dueDate: '2027-01-10' }),
  topic('week', { horizon: 'week' }),
  topic('january', { horizon: 'month', next: '2027-01-04' }),
  topic('month', { horizon: 'month' }),
  topic('march', { horizon: 'someday', next: '2027-03-01' }),
  topic('someday', { horizon: 'someday' }),
]
const ids = (ts: TopicView[] = []) => ts.map((t) => t.id)

describe('days', () => {
  it('start at 4:00', () => {
    expect(currentDay(new Date(2026, 11, 11, 3, 59).getTime())).toBe('2026-12-10')
    expect(currentDay(new Date(2026, 11, 11, 4, 0).getTime())).toBe('2026-12-11')
    expect(currentDay(new Date(2027, 0, 1, 1, 0).getTime())).toBe('2026-12-31')
  })
  it('cover seven days, or five weeks from Monday', () => {
    expect([weekOf(today)[0], weekOf(today)[6]]).toEqual(['2026-12-10', '2026-12-16'])
    expect([monthOf(today)[0], monthOf(today)[34]]).toEqual(['2026-12-07', '2027-01-10'])
    expect(monthOf('2026-12-13')[0]).toBe('2026-12-07') // a Sunday
    expect(monthOf('2026-12-14')[0]).toBe('2026-12-14')
    expect(addDays('2026-03-28', 2)).toBe('2026-03-30') // clocks change
    expect(['2026-12-11', '2026-12-12', '2026-12-13', '2026-12-14'].map(isWeekend)).toEqual([false, true, true, false])
  })
})

describe('layout', () => {
  it('shows every topic once, at every zoom', () => {
    for (const zoom of ['day', 'week', 'month'] as Zoom[]) {
      const l = layout(all, zoom, today)
      const shown = [...[...l.days.values()].flat(), ...l.loose, ...l.tray.flatMap((s) => s.topics)]
      expect(ids(shown).sort(), zoom).toEqual(ids(all).sort())
    }
  })
  it('puts what is further away in the tray', () => {
    const tray = (zoom: Zoom) => layout(all, zoom, today).tray.map((s) => [s.title, ...ids(s.topics)])
    expect(tray('day')).toEqual([['This week', 'monday', 'week'], ['Within a month', 'january', 'month'], ['Someday', 'march', 'someday']])
    expect(tray('week')).toEqual([['Within a month', 'january', 'month'], ['Someday', 'march', 'someday']])
    expect(tray('month')).toEqual([['Later', 'march'], ['Someday', 'someday']])
  })
  it('puts plants on the day to work, and flags on deadlines', () => {
    const l = layout(all, 'month', today)
    expect(ids(l.days.get('2026-12-14'))).toEqual(['monday'])
    expect(ids(l.days.get('2027-01-04'))).toEqual(['january'])
    expect(ids(l.today).sort()).toEqual(['back', 'now'])
    expect(ids(l.loose)).toEqual(['week', 'month'])
    expect([...l.due].map(([day, ts]) => [day, ...ids(ts)]).sort()).toEqual([[today, 'now'], ['2026-12-12', 'back'], ['2027-01-10', 'monday']])
  })
  it('leaves out of the day the greenhouses that are off', () => {
    const l = layout([topic('home', {}), topic('work', { greenhouseId: 'g2' })], 'day', today, new Set(['g2']))
    expect(ids(l.today)).toEqual(['home'])
    expect([l.tray[0].title, ...ids(l.tray[0].topics)]).toEqual(['Day off', 'work'])
  })
})
