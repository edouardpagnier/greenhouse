// Which of a topic's Claude sessions is shown. A topic has one session at
// first, with the topic's id; the user may open more, each in a tab.
import type { SessionView, TopicView } from './api'

class Sessions {
  /** The session shown, by topic. */
  #chosen = $state<Record<string, string>>({})
  /** Sessions just added, which the topics do not list yet. */
  #added = $state<Record<string, string>>({})

  /** The sessions of a topic, oldest first. */
  of(t: TopicView): SessionView[] {
    const all = t.sessions?.length ? [...t.sessions] : [{ id: t.id, claudeState: 'none', helpers: 0 } as SessionView]
    const added = this.#added[t.id]
    if (added && !all.some((s) => s.id === added)) all.push({ id: added, claudeState: 'none', helpers: 0 } as SessionView)
    return all
  }

  /** The ids of sessions added but not listed yet. */
  fresh(t: TopicView): string[] {
    const added = this.#added[t.id]
    return added ? [added] : []
  }

  /** The session shown in a topic. */
  shown(t: TopicView): string {
    const all = this.of(t)
    const chosen = this.#chosen[t.id]
    return all.some((s) => s.id === chosen) ? chosen : all[0].id
  }

  show(topicId: string, sessionId: string): void {
    this.#chosen[topicId] = sessionId
  }

  /** A session was added: it shows until the topics list it. */
  added(topicId: string, sessionId: string): void {
    this.#added[topicId] = sessionId
    this.#chosen[topicId] = sessionId
  }

  /** The topics were read again. */
  listed(t: TopicView): void {
    const added = this.#added[t.id]
    if (added && t.sessions?.some((s) => s.id === added)) delete this.#added[t.id]
  }

  /** A session was closed. */
  closed(topicId: string, sessionId: string): void {
    if (this.#added[topicId] === sessionId) delete this.#added[topicId]
  }

  reset(): void {
    this.#chosen = {}
    this.#added = {}
  }
}

export const sessions = new Sessions()
