// Where topics go on the home screen, at each zoom (pure, tested with vitest).
// A plant stands on the next day the user works on it, never on its due date.
import type { GreenhouseInfo, TopicView } from './api'
import { byUrgency, localDay } from './format'

export type Zoom = 'day' | 'week' | 'month'

/** The current day. It starts at 4:00, as in internal/domain. */
export const currentDay = (now = Date.now()) => {
  const d = new Date(now)
  return addDays(localDay(d), d.getHours() < 4 ? -1 : 0)
}

const parse = (day: string) => new Date(day + 'T12:00:00Z') // noon UTC: no daylight saving

export function addDays(day: string, n: number): string {
  const d = parse(day)
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}

/** 0 = Sunday, as in a greenhouse's schedule. */
export const weekday = (day: string) => parse(day).getUTCDay()
export const isWeekend = (day: string) => weekday(day) % 6 === 0

const range = (from: string, n: number) => Array.from({ length: n }, (_, i) => addDays(from, i))

/** Seven days from today. */
export const weekOf = (today: string) => range(today, 7)
/** Five weeks, from the Monday of this one. */
export const monthOf = (today: string) => range(addDays(today, -((weekday(today) + 6) % 7)), 35)

/** The other days of the week on screen. */
export const daysAhead = (today: string) => weekOf(today).slice(1)
/** The same day, one to four weeks later. */
export const weeksAhead = (today: string) => [7, 14, 21, 28].map((n) => addDays(today, n))

/** Left for this week or this month without a day: nothing brings it back. */
export const needsDay = (t: TopicView) => !t.next && (t.horizon === 'week' || t.horizon === 'month')

/** What to ask the backend to put a topic back where it is. */
export const placeOf = (t: TopicView) => t.next || t.horizon

export interface Section {
  title: string
  /** Where a topic dropped here goes, or '' when it cannot be. For 'week' and
   * 'month', the user is asked which day. */
  drop: string
  topics: TopicView[]
}

export interface Layout {
  today: TopicView[]
  /** Topics of each day shown, today included. */
  days: Map<string, TopicView[]>
  /** Deadlines of each day shown. What is overdue is on today. */
  due: Map<string, TopicView[]>
  /** Topics of the period that have no day. */
  loose: TopicView[]
  /** What is further away than the zoom. */
  tray: Section[]
}

/** Greenhouses with their own days are left alone on the others, unless one is on screen. */
export const offOn = (day: string, greenhouses: GreenhouseInfo[], current: string) =>
  new Set(
    greenhouses.filter((g) => current === '' && g.ownSchedule && !(g.days ?? []).includes(weekday(day))).map((g) => g.id),
  )

/** The next day something is planned for, and what. */
export function upcoming(topics: TopicView[]): { day: string; topics: TopicView[] } | undefined {
  const later = topics.filter((t) => t.next && t.horizon !== 'today')
  const day = later.map((t) => t.next).sort()[0]
  return day ? { day, topics: later.filter((t) => t.next === day) } : undefined
}

/** `off` holds the greenhouses that do not work today: they stay out of the day. */
export function layout(topics: TopicView[], zoom: Zoom, today: string, off: ReadonlySet<string> = new Set()): Layout {
  const shown = new Set(zoom === 'day' ? [today] : zoom === 'week' ? weekOf(today) : monthOf(today))
  const out: Layout = { today: [], days: new Map(), due: new Map(), loose: [], tray: [] }
  const resting: TopicView[] = []
  const week: TopicView[] = []
  const month: TopicView[] = []
  const someday: TopicView[] = []
  const add = (to: Map<string, TopicView[]>, day: string, t: TopicView) => to.set(day, [...(to.get(day) ?? []), t])

  for (const t of [...topics].sort(byUrgency)) {
    const due = t.dueDate && t.dueDate < today ? today : t.dueDate
    if (due && shown.has(due)) add(out.due, due, t)

    if (t.horizon === 'today') {
      if (zoom === 'day' && off.has(t.greenhouseId)) resting.push(t)
      else {
        out.today.push(t)
        add(out.days, today, t)
      }
    } else if (t.next && shown.has(t.next)) add(out.days, t.next, t)
    else if (!t.next && ((zoom !== 'day' && t.horizon === 'week') || (zoom === 'month' && t.horizon === 'month'))) out.loose.push(t)
    else if (t.horizon === 'week') week.push(t)
    else if (t.horizon === 'month' || (zoom === 'month' && t.next)) month.push(t)
    else someday.push(t)
  }

  if (resting.length) out.tray.push({ title: 'Day off', drop: '', topics: resting })
  if (zoom === 'day') out.tray.push({ title: 'This week', drop: 'week', topics: week })
  if (zoom !== 'month') out.tray.push({ title: 'Within a month', drop: 'month', topics: month })
  else if (month.length) out.tray.push({ title: 'Later', drop: '', topics: month })
  out.tray.push({ title: 'Someday', drop: 'someday', topics: someday })
  return out
}
