import { Events } from '@wailsio/runtime'
import { EVENT_TOPICS_CHANGED, TopicService, type TopicView } from './api'

/** Reactive cache of topics, refreshed whenever the backend reports a change. */
class TopicStore {
  active = $state<TopicView[]>([])
  herbarium = $state<TopicView[]>([])
  loaded = $state(false)
  error = $state('')

  #pending = false

  /** Coalesces bursts of change events into one reload. */
  refresh = () => {
    if (this.#pending) return
    this.#pending = true
    queueMicrotask(async () => {
      this.#pending = false
      try {
        const [active, herbarium] = await Promise.all([TopicService.Active(), TopicService.Herbarium()])
        this.active = active ?? []
        this.herbarium = herbarium ?? []
        this.error = ''
      } catch (e) {
        this.error = String(e)
      } finally {
        this.loaded = true
      }
    })
  }

  /** Starts listening; returns the unsubscribe function. */
  start(): () => void {
    this.refresh()
    // Plants grow, wilt and wake up with time alone.
    const timer = setInterval(this.refresh, 60_000)
    const off = Events.On(EVENT_TOPICS_CHANGED, this.refresh)
    return () => {
      clearInterval(timer)
      off()
    }
  }

  byId(id: string | null): TopicView | undefined {
    if (!id) return undefined
    return this.active.find((t) => t.id === id) ?? this.herbarium.find((t) => t.id === id)
  }
}

export const topics = new TopicStore()
