import { MorningService, type MorningBand, type MorningFocus, type TopicView } from './api'
import { addDays } from './calendar'
import { dueStatus } from './format'

/** What Claude is told about: the topics of the day, and those waiting for the user. */
export function concerned(today: TopicView[], visible: TopicView[], day: string): string[] {
  const ids = new Set(today.map((t) => t.id))
  const soon = addDays(day, 2)
  for (const t of visible) {
    const due = t.dueDate && (dueStatus(t.dueDate, day) === 'overdue' || t.dueDate <= soon)
    if (t.bud || t.minutesReady || t.claudeState === 'waiting_input' || t.claudeState === 'done_unread' || due) ids.add(t.id)
  }
  return [...ids]
}

/** The start of the day: the band Claude writes in the morning, and the topic to tackle now. */
class Morning {
  band = $state.raw<MorningBand>()
  /** The band is being written. */
  writing = $state(false)
  problem = $state('')

  focus = $state.raw<MorningFocus>()
  /** Claude is choosing. */
  choosing = $state(false)
  focusProblem = $state('')
  /** The band's suggestion was dismissed. */
  focusHidden = $state(false)
  /** Topics the user did not want to do now, today. */
  refused = $state<string[]>([])

  #asked = '' // the day the band was asked for
  #refusedOn = ''

  /** Asks for the band of the day, once a day. */
  async start(day: string, ids: string[]) {
    if (this.#asked === day) return
    this.#asked = day
    this.writing = true
    this.problem = ''
    try {
      this.band = await MorningService.Today(ids)
    } catch (e) {
      this.problem = `Claude could not look at your day: ${String(e)}`
    } finally {
      this.writing = false
    }
  }

  /** Lets start ask again, after a problem. */
  retry(day: string, ids: string[]) {
    this.#asked = ''
    return this.start(day, ids)
  }

  async close() {
    this.problem = ''
    if (this.band) this.band = { ...this.band, closed: true }
    try {
      await MorningService.Close()
    } catch {
      // It comes back on the next start, at worst.
    }
  }

  /** Asks Claude for the topic to tackle now, other than instead, the one suggested before. */
  async suggest(day: string, ids: string[], instead?: string) {
    if (this.#refusedOn !== day) {
      this.#refusedOn = day
      this.refused = []
    }
    if (instead && !this.refused.includes(instead)) this.refused = [...this.refused, instead]
    this.choosing = true
    this.focusProblem = ''
    this.focusHidden = false
    this.focus = undefined
    try {
      this.focus = await MorningService.Focus(ids, this.refused)
    } catch (e) {
      this.focusProblem = String(e).includes('nothing to look at') ? 'Nothing else for today.' : `Claude could not choose: ${String(e)}`
    } finally {
      this.choosing = false
    }
  }

  /** Hides the suggestion, the band's included. */
  /** Forgets everything, as on a new day. */
  reset() {
    this.band = this.focus = undefined
    this.writing = this.choosing = this.focusHidden = false
    this.problem = this.focusProblem = ''
    this.refused = []
    this.#asked = this.#refusedOn = ''
  }

  dismissFocus() {
    this.focus = undefined
    this.focusProblem = ''
    this.focusHidden = true
  }
}

export const morning = new Morning()
