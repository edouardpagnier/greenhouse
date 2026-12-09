import { Events } from '@wailsio/runtime'
import { EVENT_MEETING_STATE, MeetingService, type MeetingState } from './api'

/** The recording in progress, followed live. */
class MeetingStore {
  state = $state<MeetingState>()
  /** Waiting for macOS, which may be asking for permissions. */
  starting = $state(false)
  error = $state('')

  start(): () => void {
    const off = Events.On(EVENT_MEETING_STATE, (ev: { data: MeetingState }) => (this.state = ev.data))
    MeetingService.State().then((s) => (this.state ??= s)).catch(() => {})
    return off
  }

  /** Records in a topic, or in a new one with ''. Returns the topic, or '' if it failed. */
  async record(topicId: string, mode: 'call' | 'room'): Promise<string> {
    this.starting = true
    this.error = ''
    try {
      return await MeetingService.Start(topicId, mode)
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
      return ''
    } finally {
      this.starting = false
    }
  }

  async stop() {
    try {
      await MeetingService.Stop()
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
    }
  }
}

export const meeting = new MeetingStore()
