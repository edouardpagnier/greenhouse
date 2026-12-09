import { Events } from '@wailsio/runtime'
import { EVENT_TOPICS_CHANGED, GreenhouseService, TopicService, type GreenhouseInfo, type TopicView } from './api'

/** Reactive cache of topics and greenhouses, refreshed whenever the backend reports a change. */
class TopicStore {
  active = $state<TopicView[]>([])
  herbarium = $state<TopicView[]>([])
  greenhouses = $state<GreenhouseInfo[]>([])
  /** The greenhouse on screen, or '' for all. */
  current = $state('')
  /** The greenhouse that receives new topics. */
  plantIn = $state('')
  /** Topics of the greenhouse on screen. */
  visible = $derived(this.active.filter((t) => this.#shows(t)))
  visibleHerbarium = $derived(this.herbarium.filter((t) => this.#shows(t)))
  loaded = $state(false)
  error = $state('')

  #pending = false

  #shows(t: TopicView): boolean {
    return this.current === '' || t.greenhouseId === this.current
  }

  /** Coalesces bursts of change events into one reload. */
  refresh = () => {
    if (this.#pending) return
    this.#pending = true
    queueMicrotask(async () => {
      this.#pending = false
      try {
        const [active, herbarium, houses] = await Promise.all([
          TopicService.Active(), TopicService.Herbarium(), GreenhouseService.List(),
        ])
        this.active = active ?? []
        this.herbarium = herbarium ?? []
        this.greenhouses = houses.items ?? []
        this.current = houses.current
        this.plantIn = houses.plantIn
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

  greenhouse(id: string): GreenhouseInfo | undefined {
    return this.greenhouses.find((g) => g.id === id)
  }

  /** Shows one greenhouse, or all with ''. New topics go to the last chosen. */
  async choose(id: string) {
    if (id === this.current) return
    this.current = id
    if (id) this.plantIn = id
    try {
      await GreenhouseService.Choose(id)
    } catch (e) {
      this.error = String(e)
      this.refresh()
    }
  }

  byId(id: string | null): TopicView | undefined {
    if (!id) return undefined
    return this.active.find((t) => t.id === id) ?? this.herbarium.find((t) => t.id === id)
  }
}

export const topics = new TopicStore()
