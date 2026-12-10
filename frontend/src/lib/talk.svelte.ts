// Push to talk: what the user says while holding ⌥ Space, or the microphone
// button, becomes text to send to Claude. Transcribed on this Mac.
import { DictationService } from './api'

/** Shorter than this, the key was tapped rather than held. */
const shortest = 400

export class Talk {
  state = $state<'idle' | 'listening' | 'transcribing'>('idle')
  problem = $state('')
  #since = 0
  #starting: Promise<unknown> | undefined
  #ended = false

  constructor(private readonly heard: (text: string) => void) {}

  get busy(): boolean {
    return this.state !== 'idle'
  }

  start(): void {
    if (this.state !== 'idle') return
    this.state = 'listening'
    this.problem = ''
    this.#since = Date.now()
    this.#ended = false
    this.#starting = DictationService.Start().catch((e) => {
      this.#ended = true
      this.state = 'idle'
      this.problem = `The microphone is not available: ${String(e)}`
    })
  }

  /** Released: what was said is transcribed. */
  async stop(): Promise<void> {
    if (this.state !== 'listening' || this.#ended) return
    this.#ended = true
    await this.#starting
    if (this.state !== 'listening') return // it failed
    if (Date.now() - this.#since < shortest) {
      void DictationService.Cancel()
      this.state = 'idle'
      this.problem = 'Hold ⌥ Space while you talk.'
      return
    }
    this.state = 'transcribing'
    try {
      const text = await DictationService.Stop()
      if (text) this.heard(text)
      else this.problem = 'Nothing was heard.'
    } catch (e) {
      this.problem = `Not transcribed: ${String(e)}`
    } finally {
      this.state = 'idle'
    }
  }

  /** Forgets what is being said: the window lost the key, or the view left. */
  cancel(): void {
    if (this.state !== 'listening') return
    this.#ended = true
    void this.#starting?.then(() => DictationService.Cancel())
    this.state = 'idle'
  }
}

/** ⌥ Space, with no other modifier. */
export const isTalkKey = (e: KeyboardEvent) =>
  e.code === 'Space' && e.altKey && !e.metaKey && !e.ctrlKey && !e.shiftKey
