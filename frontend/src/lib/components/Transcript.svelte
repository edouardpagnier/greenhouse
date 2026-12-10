<!-- The text of a meeting. Paragraphs are editable; emptying one removes it. -->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Clipboard } from '@wailsio/runtime'
  import { TranscriptService, type MeetingInfo, type Segment } from '../api'
  import { clockTime, engineLabel, meetingLabel } from '../format'

  let { meeting, onclose }: { meeting: MeetingInfo; onclose: () => void } = $props()

  const SPEAKERS: Record<string, string> = { me: 'You', others: 'Others', room: 'Room' }

  let segments = $state<Segment[]>([])
  let error = $state('')
  let copied = $state(false)
  let saving: Promise<unknown> = Promise.resolve()

  onMount(async () => {
    try {
      segments = (await TranscriptService.Transcript(meeting.id)) ?? []
    } catch (e) {
      error = String(e)
    }
  })

  /** Saves in order, so that the last change wins. */
  function edit(index: number, change: Partial<Segment>) {
    const next = segments.map((s, i) => (i === index ? { ...s, ...change } : s)).filter((s) => s.text.trim())
    segments = next
    saving = saving
      .then(() => TranscriptService.Save(meeting.id, next))
      .then(() => (error = ''))
      .catch((e) => (error = `Not saved: ${e instanceof Error ? e.message : e}`))
  }

  /** As high as its text, also when the window is resized. */
  function grow(area: HTMLTextAreaElement, _text: string) {
    const fit = () => {
      area.style.height = 'auto'
      area.style.height = `${area.scrollHeight + 2}px`
    }
    let width = 0
    const resized = new ResizeObserver(() => {
      if (area.clientWidth !== width) fit()
      width = area.clientWidth
    })
    resized.observe(area)
    area.addEventListener('input', fit)
    fit()
    return { update: fit, destroy: () => resized.disconnect() }
  }

  async function copy() {
    const text = segments.map((s) => `[${clockTime(s.startMs)}] ${SPEAKERS[s.speaker]}: ${s.text}`).join('\n\n')
    try {
      await Clipboard.SetText(text)
      copied = true
      setTimeout(() => (copied = false), 2000)
    } catch (e) {
      error = String(e)
    }
  }
</script>

<section class="transcript" aria-label="Transcript">
  <header>
    <strong>{meetingLabel(meeting.startedAt)}</strong>
    <span class="faint">{engineLabel(meeting.engine)}</span>
    <span class="spacer"></span>
    <button class="ghost" onclick={copy} disabled={!segments.length}>{copied ? 'Copied' : 'Copy all'}</button>
    <button class="ghost" onclick={onclose}>Close</button>
  </header>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <div class="text">
    {#each segments as s, i (i)}
      <div class="segment">
        <span class="faint time">{clockTime(s.startMs)}</span>
        {#if s.speaker === 'room'}
          <span class="who">Room</span>
        {:else}
          <button class="ghost who" class:me={s.speaker === 'me'} title="Change who is talking"
            onclick={() => edit(i, { speaker: (s.speaker === 'me' ? 'others' : 'me') as Segment['speaker'] })}>{SPEAKERS[s.speaker]}</button>
        {/if}
        <textarea
          rows="1"
          use:grow={s.text}
          aria-label="Paragraph at {clockTime(s.startMs)}"
          value={s.text}
          onchange={(e) => edit(i, { text: e.currentTarget.value })}
        ></textarea>
      </div>
    {/each}
  </div>
</section>

<style>
  .transcript { flex: 1; min-height: 160px; display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: var(--radius); overflow: hidden; }
  header { display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 2px 8px 2px 12px; border-bottom: 1px solid var(--line); background: var(--bg-sunken); }
  .spacer { flex: 1; }
  .text { flex: 1; overflow: auto; padding: 8px 12px; }
  .segment { display: grid; grid-template-columns: 52px 58px 1fr; align-items: start; gap: 4px; }
  .time { padding-top: 5px; font-variant-numeric: tabular-nums; }
  .who { padding: 4px 6px; text-align: left; color: var(--text-soft); }
  .who.me { color: var(--leaf); }
  textarea { width: 100%; resize: none; border-color: transparent; background: transparent; padding: 4px 6px; overflow: hidden; }
  textarea:hover, textarea:focus { border-color: var(--line); background: var(--bg-elev); }
  .error { margin: 6px 12px 0; color: var(--sun); }
</style>
