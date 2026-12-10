<!-- The meetings of a topic. -->
<script lang="ts">
  import { MeetingService, MinutesService, TranscriptService, type MeetingInfo, type TopicView } from '../api'
  import { clockTime, meetingLabel } from '../format'
  import { meeting } from '../meeting.svelte'
  import LanguageButton from './LanguageButton.svelte'

  type View = 'transcript' | 'minutes'
  let {
    topic, onshow,
  }: { topic: TopicView; onshow: (m: MeetingInfo, view: View) => void } = $props()

  let items = $state<MeetingInfo[]>([])
  let removing = $state('')
  let error = $state('')
  let loads = 0

  async function load(id: string) {
    const n = ++loads
    try {
      const list = (await MeetingService.List(id)) ?? []
      if (n === loads) items = list
    } catch (e) {
      if (n === loads) error = String(e)
    }
  }

  let id = $derived(topic.id)
  let recording = $derived(meeting.state?.recording ?? false)
  $effect(() => {
    void id
    items = []
    removing = error = ''
  })
  let live = $derived(meeting.transcription)
  let revision = $derived(live?.revision)
  let written = $derived(meeting.minutes?.revision)
  // Also when a recording, a transcription or minutes start or end, wherever it was asked.
  $effect(() => {
    void recording
    void revision
    void written
    void topic.minutesReady // read from elsewhere
    void load(id)
  })

  function progress(m: MeetingInfo): string {
    if (live?.step === 'downloading' && (live.meetingId === m.id || !live.meetingId)) {
      return `Downloading Whisper, ${Math.floor(100 * live.progress)}%`
    }
    if (live?.step && live.meetingId === m.id) return `Transcribing, ${Math.floor(100 * live.progress)}%`
    if (m.needsDownload) return 'Whisper needs its model from huggingface.co, 575 MB, once'
    return 'Waiting to be transcribed'
  }

  async function run(action: () => Promise<unknown>) {
    try {
      await action()
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
  }

  const remove = (m: string) =>
    run(async () => {
      await MeetingService.Delete(m)
      removing = ''
      await load(id)
    })
</script>

{#if items.length || error}
  <section aria-label="Meetings">
    <h2>Meetings</h2>
    <ul>
      {#each items as m (m.id)}
        <li>
          <span class="date">{meetingLabel(m.startedAt)}</span>
          {#if m.recording}
            <span class="chip bud">recording</span>
          {:else}
            <span class="faint">{clockTime(m.durationMs)} · {m.mode === 'call' ? 'call' : 'room'}</span>
            <span class="actions">
              {#if removing === m.id}
                <span class="muted">Delete this meeting for good{m.hasTranscript ? ', with its transcript' : ''}{m.hasMinutes ? ' and minutes' : ''}?</span>
                <button onclick={() => remove(m.id)}>Delete</button>
                <button class="ghost" onclick={() => (removing = '')}>Keep</button>
              {:else}
                {#if m.hasTranscript}
                  <button onclick={() => onshow(m, 'transcript')}>Transcript</button>
                  {#if m.minutesPending}
                    <span class="muted">{meeting.minutes?.meetingId === m.id ? 'Claude is writing the minutes…' : 'Waiting for the minutes'}</span>
                    <button class="ghost" onclick={() => run(() => MinutesService.Cancel(m.id))}>Cancel</button>
                  {:else if m.hasMinutes}
                    <button class:unread={m.minutesUnread} onclick={() => ((m.minutesUnread = false), onshow(m, 'minutes'))}>Minutes</button>
                  {:else}
                    <button title="Sends the transcript to Claude" onclick={() => run(() => MinutesService.Write(m.id))}>
                      {m.minutesFailed ? 'Try the minutes again' : 'Write the minutes'}
                    </button>
                  {/if}
                {:else if m.pending}
                  <span class="muted">{progress(m)}</span>
                  {#if m.needsDownload}
                    <button onclick={() => run(() => TranscriptService.Download())}>Download and transcribe</button>
                  {/if}
                  <button class="ghost" onclick={() => run(() => TranscriptService.Cancel(m.id))}>Cancel</button>
                {:else if m.hasAudio}
                  {#if !m.failed}<span class="muted">Not transcribed</span>{/if}
                  <LanguageButton
                    label={m.failed ? 'Try again' : 'Transcribe'}
                    hint="Transcribe in"
                    onpick={(l) => run(() => TranscriptService.Transcribe(m.id, l))}
                  />
                {/if}
                <button class="ghost" onclick={() => (removing = m.id)}>Delete…</button>
              {/if}
            </span>
            {#if m.failed}<p class="error below" role="alert">{m.failed}</p>{/if}
            {#if m.minutesFailed && !m.minutesPending}<p class="error below" role="alert">No new minutes. {m.minutesFailed}</p>{/if}
            {#if m.needsDownload && live?.downloadFailed}<p class="error below" role="alert">{live.downloadFailed}</p>{/if}
          {/if}
        </li>
      {/each}
    </ul>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
  </section>
{/if}

<style>
  h2 { margin: 0 0 4px; font-size: 15px; font-weight: 600; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; padding: 10px 0; border-top: 1px solid var(--line); }
  .date { font-weight: 600; }
  .actions { flex-basis: 100%; display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .below { flex-basis: 100%; }
  .unread { background: var(--bud); border-color: var(--bud); color: var(--bg); font-weight: 600; }
  .error { margin: 4px 0 0; color: var(--sun); }
</style>
