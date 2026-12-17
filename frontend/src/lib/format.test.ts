import { describe, expect, it } from 'vitest'
import { byUrgency, dayLabel, dueLabel, dueStatus, longDay, longRange, reason, urgency } from './format'
import type { TopicView } from './api'

const base: TopicView = {
  id: 'x', title: 't', notes: '', horizon: 'today', dueDate: '', folder: '', claudeState: 'none', helpers: 0,
  sessions: [], lastUserActivityAt: 0, lastClaudeEventAt: 0, staleAfterMinutes: 0, next: '', late: false,
  greenhouseId: 'g1', status: 'active', harvestedAt: 0, createdAt: 0, updatedAt: 0, bud: false, minutesReady: false,
  size: 'sprout', vigor: 1, wilting: false, cutting: null, openCuttings: 0,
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
    expect(dayLabel('2026-12-14')).toBe('Mon 14 Dec')
    expect(longDay('2026-12-10')).toBe('Thursday 10 December')
    expect(longRange('2026-12-10', '2026-12-16')).toBe('10 to 16 December')
    expect(longRange('2026-12-07', '2027-01-10')).toBe('7 December to 10 January')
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

  it('then puts the next days in order', () => {
    const ts = [topic({ id: 'none' }), topic({ id: 'late', next: '2026-12-20' }), topic({ id: 'soon', next: '2026-12-14' })]
    expect(ts.sort(byUrgency).map((t) => t.id)).toEqual(['soon', 'late', 'none'])
  })

  it('breaks ties by age', () => {
    const a = topic({ id: 'a', createdAt: 2 })
    const b = topic({ id: 'b', createdAt: 1 })
    expect([a, b].sort(byUrgency).map((t) => t.id)).toEqual(['b', 'a'])
  })
})

describe('reason', () => {
  it('tells what is new first', () => {
    expect(reason(topic({ claudeState: 'waiting_input', minutesReady: true }))).toEqual({ text: 'Claude has a question', action: 'Answer' })
    expect(reason(topic({ minutesReady: true, late: true })).action).toBe('Read')
    expect(reason(topic({ horizon: 'today', late: true })).text).toBe('Left from an earlier day')
    expect(reason(topic({ horizon: 'today', next: '2026-12-14' })).text).toBe('Planned for Mon 14 Dec, back before that')
    expect(reason(topic({ horizon: 'someday' })).text).toBe('')
    expect(reason(topic({ claudeState: 'running', helpers: 1 })).text).toBe('Claude is working, with 1 helper')
    expect(reason(topic({ claudeState: 'running', helpers: 2 })).text).toBe('Claude is working, with 2 helpers')
  })
})
