import type { Minutes, TopicView } from './api'

/** The interface is in English only, whatever the system language. */
const LOCALE = 'en-GB'

export type Horizon = 'today' | 'week' | 'month' | 'someday'

export const HORIZONS: { id: Horizon; label: string }[] = [
  { id: 'today', label: 'Today' },
  { id: 'week', label: 'This week' },
  { id: 'month', label: 'This month' },
  { id: 'someday', label: 'Someday' },
]

export function horizonLabel(h: string): string {
  return HORIZONS.find((x) => x.id === h)?.label ?? h
}

/** Local calendar day as YYYY-MM-DD. */
export function localDay(d: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

export type DueStatus = 'none' | 'overdue' | 'today' | 'soon' | 'later'

/** "soon" means within the next two days. */
export function dueStatus(due: string, today = localDay()): DueStatus {
  if (!due) return 'none'
  if (due < today) return 'overdue'
  if (due === today) return 'today'
  const days = (Date.parse(due) - Date.parse(today)) / 86_400_000
  return days <= 2 ? 'soon' : 'later'
}

export function dueLabel(due: string, today = localDay()): string {
  switch (dueStatus(due, today)) {
    case 'none': return ''
    case 'overdue': return `was due ${shortDate(due)}`
    case 'today': return 'due today'
    default: return `due ${shortDate(due)}`
  }
}

export function shortDate(day: string): string {
  const [y, m, d] = day.split('-').map(Number)
  return new Date(y, m - 1, d).toLocaleDateString(LOCALE, { day: 'numeric', month: 'short' })
}

/** Short local date for a Unix-ms timestamp. */
export function dayOf(ms: number): string {
  return ms ? shortDate(localDay(new Date(ms))) : ''
}

const dateOf = (day: string) => {
  const [y, m, d] = day.split('-').map(Number)
  return new Date(y, m - 1, d)
}

/** Thursday 10 December. */
export function longDay(day: string): string {
  const d = dateOf(day)
  return `${d.toLocaleDateString(LOCALE, { weekday: 'long' })} ${d.toLocaleDateString(LOCALE, { day: 'numeric', month: 'long' })}`
}

/** 10 to 16 December, 7 December to 10 January. */
export function longRange(from: string, to: string): string {
  const long: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'long' }
  const same = from.slice(0, 7) === to.slice(0, 7)
  const start = same ? String(dateOf(from).getDate()) : dateOf(from).toLocaleDateString(LOCALE, long)
  return `${start} to ${dateOf(to).toLocaleDateString(LOCALE, long)}`
}

/** Weekday and date of a day: Mon 14 Dec. */
export function dayLabel(day: string): string {
  const [y, m, d] = day.split('-').map(Number)
  const date = new Date(y, m - 1, d)
  return `${date.toLocaleDateString(LOCALE, { weekday: 'short' })} ${shortDate(day)}`
}

/** Human "time ago" for a Unix-ms timestamp. */
export function ago(ms: number, now = Date.now()): string {
  if (!ms) return ''
  const s = Math.max(0, Math.round((now - ms) / 1000))
  if (s < 60) return 'just now'
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min ago`
  const h = Math.round(m / 60)
  if (h < 24) return `${h} h ago`
  const d = Math.round(h / 24)
  if (d < 30) return `${d} d ago`
  const mo = Math.round(d / 30)
  return mo < 12 ? `${mo} mo ago` : `${Math.round(mo / 12)} y ago`
}

/** Why a topic is there today, and what to do about it if something is new. */
export function reason(t: TopicView): { text: string; action?: string } {
  if (t.claudeState === 'waiting_input') return { text: 'Claude has a question', action: 'Answer' }
  if (t.claudeState === 'done_unread') return { text: 'Claude has finished', action: 'See' }
  if (t.minutesReady) return { text: 'Minutes to read', action: 'Read' }
  if (t.claudeState === 'running') return { text: t.helpers ? `Claude is working, with ${t.helpers} ${t.helpers === 1 ? 'helper' : 'helpers'}` : 'Claude is working' }
  if (t.horizon !== 'today') return { text: '' }
  if (t.next) return { text: `Planned for ${dayLabel(t.next)}, back before that` }
  return { text: t.late ? 'Left from an earlier day' : 'Planned for today' }
}

/**
 * Urgency rank, lower first: waiting_input > done_unread or minutes > overdue >
 * due today > wilting > the rest.
 */
export function urgency(t: TopicView, today = localDay()): number {
  if (t.claudeState === 'waiting_input') return 0
  if (t.claudeState === 'done_unread' || t.minutesReady) return 1
  if (dueStatus(t.dueDate, today) === 'overdue') return 2
  if (dueStatus(t.dueDate, today) === 'today') return 3
  if (t.wilting) return 4
  return 5
}

export function byUrgency(a: TopicView, b: TopicView): number {
  // Days to come first, in order, then no day.
  return urgency(a) - urgency(b) || (a.next || '9999').localeCompare(b.next || '9999') || a.createdAt - b.createdAt
}

/** Length of a recording: 1:05, or 1:02:03. */
export function clockTime(ms: number): string {
  const s = Math.floor(ms / 1000)
  const two = (n: number) => String(n).padStart(2, '0')
  return s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}` : `${Math.floor(s / 60)}:${two(s % 60)}`
}

/** Day and time of a meeting. */
export function meetingLabel(ms: number): string {
  return new Date(ms).toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
}

export const LANGUAGES = [
  { id: 'fr', label: 'French' },
  { id: 'en', label: 'English' },
  { id: 'auto', label: 'Detect it' },
]

export const engineLabel = (id: string) => (id === 'system' ? 'macOS' : 'Whisper')

/** Minutes as Markdown, in the language of the meeting. */
export function minutesText(m: Minutes, startedAt: number, language: string): string {
  const fr = language === 'fr'
  const day = (date: Date) => date.toLocaleDateString(fr ? 'fr-FR' : 'en-GB', { day: 'numeric', month: 'long', year: 'numeric' })
  const actions = (m.actions ?? []).map((a) => {
    const due = a.due && (fr ? `pour le ${day(new Date(a.due + 'T00:00'))}` : `by ${day(new Date(a.due + 'T00:00'))}`)
    const details = [a.owner, due].filter(Boolean).join(', ')
    return `- ${a.task}${details && ` (${details})`}`
  })
  const parts = [
    `# ${fr ? 'Réunion du' : 'Meeting of'} ${day(new Date(startedAt))}`,
    m.participants?.length ? `${fr ? 'Participants :' : 'Participants:'} ${m.participants.join(', ')}` : '',
    m.summary,
    m.decisions?.length ? `## ${fr ? 'Décisions' : 'Decisions'}\n\n${m.decisions.map((d) => `- ${d}`).join('\n')}` : '',
    actions.length ? `## Actions\n\n${actions.join('\n')}` : '',
  ]
  return parts.filter(Boolean).join('\n\n') + '\n'
}
