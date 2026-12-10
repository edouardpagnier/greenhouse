import { describe, expect, it } from 'vitest'
import { byUrgency, dueLabel, dueStatus, groupByHorizon, snoozeLabel, toDateTimeInput, tomorrowMorning, urgency } from './format'
import type { TopicView } from './api'

const base: TopicView = {
  id: 'x', title: 't', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none',
  hasSession: false, lastUserActivityAt: 0, lastClaudeEventAt: 0, staleAfterMinutes: 0, dormantUntil: 0,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 0, updatedAt: 0, bud: false, minutesReady: false, dormant: false,
  size: 'sprout', vigor: 1, wilting: false,
}
const topic = (p: Partial<TopicView>): TopicView => ({ ...base, ...p })

describe('dueStatus', () => {
  const today = '2026-12-09'
  it('classifies due dates', () => {
    expect(dueStatus('', today)).toBe('none')
    expect(dueStatus('2026-12-08', today)).toBe('overdue')
    expect(dueStatus('2026-12-09', today)).toBe('today')
    expect(dueStatus('2026-12-11', today)).toBe('soon')
    expect(dueStatus('2026-12-12', today)).toBe('later')
  })
})

describe('dates', () => {
  it('are in English whatever the system language', () => {
    expect(dueLabel('2026-01-01', '2026-12-09')).toBe('was due 1 Jan')
    const now = new Date(2026, 11, 9, 20, 0).getTime()
    expect(snoozeLabel(new Date(2026, 11, 9, 21, 5).getTime(), now)).toMatch(/^Wed,? 21:05$/)
    expect(snoozeLabel(new Date(2027, 0, 4, 9, 0).getTime(), now)).toMatch(/^4 Jan,? (at )?09:00$/)
  })

  it('fill date and time fields in local time', () => {
    const at = new Date(2026, 0, 4, 9, 5).getTime()
    expect(toDateTimeInput(at)).toBe('2026-01-04T09:05')
    expect(new Date(toDateTimeInput(at)).getTime()).toBe(at)
  })
})

describe('urgency', () => {
  it('orders waiting > done > overdue > due today > wilting > rest', () => {
    const today = '2026-12-09'
    const ranks = [
      topic({ claudeState: 'waiting_input' }),
      topic({ claudeState: 'done_unread' }),
      topic({ dueDate: '2026-12-01' }),
      topic({ dueDate: today }),
      topic({ wilting: true }),
      topic({}),
    ].map((t) => urgency(t, today))
    expect(ranks).toEqual([...ranks].sort((a, b) => a - b))
    expect(new Set(ranks).size).toBe(6)
  })

  it('breaks ties by age', () => {
    const a = topic({ id: 'a', createdAt: 2 })
    const b = topic({ id: 'b', createdAt: 1 })
    expect([a, b].sort(byUrgency).map((t) => t.id)).toEqual(['b', 'a'])
  })
})

describe('groupByHorizon', () => {
  it('keeps horizon order and skips empty groups', () => {
    const groups = groupByHorizon([topic({ id: '1', horizon: 'someday' }), topic({ id: '2', horizon: 'today' })])
    expect(groups.map((g) => g.id)).toEqual(['today', 'someday'])
  })
})

describe('tomorrowMorning', () => {
  it('is 9:00 the next day', () => {
    const d = new Date(tomorrowMorning(new Date(2026, 11, 31, 22, 15)))
    expect([d.getFullYear(), d.getMonth(), d.getDate(), d.getHours(), d.getMinutes()]).toEqual([2027, 0, 1, 9, 0])
  })
})
