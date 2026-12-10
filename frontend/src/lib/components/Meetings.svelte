<!-- The meetings of a topic. -->
<script lang="ts">
  import { MeetingService, TranscriptService, type MeetingInfo, type TopicView } from '../api'
  import { clockTime, meetingLabel } from '../format'
  import { meeting } from '../meeting.svelte'
  import LanguageButton from './LanguageButton.svelte'
  import RecordMeeting from './RecordMeeting.svelte'

  let { topic, shown = '', onshow }: { topic: TopicView; shown?: string; onshow: (m: MeetingInfo) => void } = $props()

  let items = $state<MeetingInfo[]>([])
  let open = $state(false)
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
  // Also when a recording or a transcription starts or ends, wherever it was asked.
  $effect(() => {
    void recording
    void revision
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

<section>
  <div class="head">
    {#if items.length}
      <button class="ghost toggle" onclick={() => (open = !open)} aria-expanded={open}>{open ? '▾' : '▸'} Meetings {items.length}</button>
    {/if}
    {#key id}<RecordMeeting topicId={id} onstarted={() => (open = true)} />{/key}
  </div>
  {#if open && items.length}
    <ul>
      {#each items as m (m.id)}
        <li>
          <span>{meetingLabel(m.startedAt)}</span>
          {#if m.recording}
            <span class="chip bud">recording</span>
          {:else}
            <span class="faint">{clockTime(m.durationMs)} · {m.mode === 'call' ? 'video call' : 'room'}</span>
            <span class="actions">
              {#if removing === m.id}
                <span class="muted">Delete this meeting for good{m.hasTranscript ? ', with its transcript' : ''}?</span>
                <button onclick={() => remove(m.id)}>Delete</button>
                <button class="ghost" onclick={() => (removing = '')}>Keep</button>
              {:else}
                {#if m.hasTranscript}
                  <button class="ghost" class:active={shown === m.id} onclick={() => onshow(m)}>Transcript</button>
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
            {#if m.needsDownload && live?.downloadFailed}<p class="error below" role="alert">{live.downloadFailed}</p>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .head { display: flex; align-items: flex-start; gap: 10px; }
  .head > :global(.record:first-child) { padding-left: 0; }
  .toggle { padding-left: 0; color: var(--text-soft); }
  ul { list-style: none; margin: 4px 0 0; padding: 0; max-height: 32vh; overflow: auto; }
  .below { flex-basis: 100%; }
  .active { background: var(--bg-elev); border-color: var(--line); }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 10px; min-height: 30px; border-top: 1px solid var(--line); }
  .actions { margin-left: auto; display: flex; align-items: center; gap: 4px; }
  .error { margin: 4px 0 0; color: var(--sun); }
</style>
