import { Events } from '@wailsio/runtime'
import {
  EVENT_MEETING_STATE, EVENT_MINUTES, EVENT_TRANSCRIPTION, MeetingService, MinutesService, TranscriptService,
  type MeetingState, type MinutesState, type TranscriptionState,
} from './api'

/** The recording, the transcription and the minutes in progress, followed live. */
class MeetingStore {
  state = $state<MeetingState>()
  transcription = $state<TranscriptionState>()
  minutes = $state<MinutesState>()
  /** Waiting for macOS, which may be asking for permissions. */
  starting = $state(false)
  error = $state('')

  start(): () => void {
    const offs = [
      Events.On(EVENT_MEETING_STATE, (ev: { data: MeetingState }) => (this.state = ev.data)),
      Events.On(EVENT_TRANSCRIPTION, (ev: { data: TranscriptionState }) => (this.transcription = ev.data)),
      Events.On(EVENT_MINUTES, (ev: { data: MinutesState }) => (this.minutes = ev.data)),
    ]
    MeetingService.State().then((s) => (this.state ??= s)).catch(() => {})
    TranscriptService.State().then((s) => (this.transcription ??= s)).catch(() => {})
    MinutesService.State().then((s) => (this.minutes ??= s)).catch(() => {})
    return () => offs.forEach((off) => off())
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

  /** Its transcription follows, in the default language with ''. */
  async stop(language = '') {
    try {
      await MeetingService.Stop(language)
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e)
    }
  }
}

export const meeting = new MeetingStore()
