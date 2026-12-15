// The gardener asks to tell a topic's Claude session something: the message is
// typed into the session shown in that topic, started if needed, once Claude
// Code takes messages.
import { sessions } from './sessions.svelte'
import { terminals } from './terminals.svelte'
import type { TopicView } from './api'

const pause = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** Sends the message; false when the session never took it. */
export async function deliver(topic: TopicView | undefined, topicId: string, message: string, wait = 500): Promise<boolean> {
  const term = terminals.get(topic ? sessions.shown(topic) : topicId)
  await term.sync()
  if (!term.running) await term.start()
  for (let i = 0; i < 60 && !(term.running && term.atPrompt); i++) await pause(wait) // starting, or busy
  for (let i = 0; i < 3; i++) {
    if (await term.say(message)) return true
    await pause(wait * 2)
  }
  term.error = 'The message of the gardener could not be typed in this session.'
  return false
}
