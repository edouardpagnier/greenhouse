import { SearchService, type SearchResult } from './api'

/** The search on screen. It is kept while a result is open, to come back to it. */
class Search {
  query = $state('')
  results = $state.raw<SearchResult[]>([])
  /** The query of the results. */
  answered = $state('')
  error = $state('')
  #timer: ReturnType<typeof setTimeout> | undefined
  #asked = 0

  type(query: string) {
    this.query = query
    clearTimeout(this.#timer)
    this.#timer = setTimeout(() => void this.run(), 150)
  }

  async run() {
    clearTimeout(this.#timer)
    const n = ++this.#asked
    const query = this.query
    try {
      const results = query.trim() ? ((await SearchService.Find(query)) ?? []) : []
      if (n !== this.#asked) return
      this.results = results
      this.answered = query.trim()
      this.error = ''
    } catch (e) {
      if (n === this.#asked) this.error = e instanceof Error ? e.message : String(e)
    }
  }
}

export const search = new Search()
