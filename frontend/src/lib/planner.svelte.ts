import { TopicService, type TopicView } from './api'
import { currentDay, placeOf, type Zoom } from './calendar'

/** Which day of the week or of the month a topic goes to, asked at a point of the window. */
export interface Question {
  topic: TopicView
  period: 'week' | 'month'
  x: number
  y: number
}

/** The home screen: its zoom, what was decided today, and how to undo it. */
class Planner {
  zoom = $state<Zoom>('day')
  /** The current day, kept up to date by the home screen. */
  today = $state(currentDay())
  /** Topics dealt with today, which stay in the list: where they were before. */
  decided = $state<Record<string, string>>({})
  /** The last topic moved by hand. */
  moved = $state.raw<{ id: string; title: string; before: string }>()
  asking = $state.raw<Question>()
  error = $state('')

  /** Once a day, what was decided the day before goes away. */
  tick = () => {
    const day = currentDay()
    if (day === this.today) return
    this.today = day
    this.decided = {}
    this.moved = undefined
  }

  done = (t: TopicView) => this.#decide(t, () => TopicService.DoneForToday(t.id))
  harvest = (t: TopicView) => this.#decide(t, () => TopicService.Harvest(t.id))

  /** Changes the day of a topic just dealt with. */
  change = (t: TopicView, next: string) => this.#run(() => TopicService.PlanNext(t.id, next))

  undo = (t: TopicView) =>
    this.#run(async () => {
      if (t.status === 'harvested') await TopicService.Replant(t.id)
      else await TopicService.PlanNext(t.id, this.decided[t.id])
      delete this.decided[t.id]
    })

  /** Moves a topic dropped on a day or on someday. This week and this month need a day. */
  drop = (t: TopicView, to: string, x: number, y: number) => {
    if (to === 'week' || to === 'month') this.asking = { topic: t, period: to, x, y }
    else return this.#move(t, to)
  }

  answer = (day: string) => {
    const t = this.asking?.topic
    this.asking = undefined
    if (t) return this.#move(t, day)
  }

  #move(t: TopicView, to: string) {
    const before = placeOf(t)
    if (!to || to === before || (to === this.today && before === 'today')) return
    return this.#run(async () => {
      await TopicService.PlanNext(t.id, to)
      delete this.decided[t.id]
      this.moved = { id: t.id, title: t.title, before }
    })
  }

  undoMove = () =>
    this.#run(async () => {
      if (this.moved) await TopicService.PlanNext(this.moved.id, this.moved.before)
      this.moved = undefined
    })

  #decide(t: TopicView, action: () => Promise<unknown>) {
    const before = placeOf(t)
    return this.#run(async () => {
      await action()
      this.decided[t.id] = before
      this.moved = undefined
    })
  }

  async #run(action: () => Promise<unknown>) {
    try {
      await action()
      this.error = ''
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
    }
  }
}

export const planner = new Planner()
