import { ReviewService, TopicService, type ReviewItem, type TopicView } from './api'
import { localDay } from './format'

export type Choice = 'today' | 'tomorrow' | 'week' | 'month' | 'someday' | 'harvest'

/** Today's review. Topics stay in the list once decided, also after looking at one of them. */
class Review {
  items = $state.raw<ReviewItem[]>([])
  decided = $state<Record<string, Choice>>({})
  loaded = $state(false)
  error = $state('')
  #day = ''
  #before: Record<string, string> = {}

  async load() {
    try {
      const found = (await ReviewService.Items()) ?? []
      if (this.#day !== localDay()) {
        this.#day = localDay()
        this.items = []
        this.decided = {}
      }
      const known = new Set(this.items.map((i) => i.topicId))
      this.items = [...this.items, ...found.filter((i) => !known.has(i.topicId))]
      this.error = ''
    } catch (e) {
      this.error = String(e)
    }
    this.loaded = true
  }

  async decide(t: TopicView, choice: Choice) {
    await this.#run(async () => {
      if (choice === 'harvest') await TopicService.Harvest(t.id)
      else await TopicService.PlanNext(t.id, choice)
      this.#before[t.id] = t.next || t.horizon
      this.decided[t.id] = choice
    })
  }

  async undo(t: TopicView) {
    await this.#run(async () => {
      const choice = this.decided[t.id]
      if (choice === 'harvest') await TopicService.Replant(t.id)
      else await TopicService.PlanNext(t.id, this.#before[t.id])
      delete this.decided[t.id]
    })
  }

  async #run(action: () => Promise<void>) {
    try {
      await action()
      this.error = ''
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
    }
  }
}

export const review = new Review()
