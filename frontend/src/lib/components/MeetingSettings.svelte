<!-- How meetings are transcribed. Every change is saved at once. -->
<script lang="ts">
  import { TranscriptService, type Choice, type TranscribeOptions } from '../api'
  import { engineLabel, LANGUAGES } from '../format'
  import { meeting } from '../meeting.svelte'

  let { minutes, onminutes }: { minutes: boolean; onminutes: (on: boolean) => void } = $props()

  let options = $state.raw<TranscribeOptions>()
  let error = $state('')

  const enginesFor = (l: string) => ['system', 'whisper'].filter((e) => options?.engines?.[e]?.includes(l))
  let languages = $derived(LANGUAGES.filter((l) => enginesFor(l.id).length))
  let live = $derived(meeting.transcription)
  let revision = $derived(live?.revision)

  async function run(action?: () => Promise<unknown>) {
    try {
      await action?.()
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    }
    options = await TranscriptService.Options().catch(() => options)
  }
  $effect(() => {
    void revision // the download may be over
    void run()
  })

  const save = (change: Partial<Choice>) => run(() => TranscriptService.SaveChoice({ ...options!.choice, ...change }))
</script>

<section>
  <h3>Meetings</h3>
  <p class="hint">
    Transcribed on this Mac as soon as you stop recording. The arrow next to Stop chooses another language.
  </p>
  {#if options && languages.length}
    <label class="row">
      <span>Language</span>
      <select aria-label="Meeting language" value={options.choice.language} onchange={(e) => save({ language: e.currentTarget.value })}>
        {#each languages as l (l.id)}<option value={l.id}>{l.label}</option>{/each}
      </select>
    </label>
    {#each languages.filter((l) => l.id !== 'auto') as l (l.id)}
      <label class="row">
        <span>{l.label} with</span>
        <select
          aria-label="{l.label} with"
          value={options.choice.engines?.[l.id]}
          onchange={(e) => save({ engines: { ...options!.choice.engines, [l.id]: e.currentTarget.value } })}
        >
          {#each enginesFor(l.id) as e (e)}<option value={e}>{engineLabel(e)}</option>{/each}
        </select>
      </label>
    {/each}
    <p class="hint">macOS is faster, Whisper more accurate in English. Only Whisper can detect the language.</p>
    {#if options.engines?.whisper}
      <div class="row">
        <span>Whisper model</span>
        {#if live?.step === 'downloading'}
          <span class="muted">Downloading, {Math.floor(100 * live.progress)}%</span>
        {:else if options.downloadMB}
          <button onclick={() => run(() => TranscriptService.Download())}>Download ({options.downloadMB} MB)</button>
        {:else}
          <span class="muted">Ready</span>
        {/if}
      </div>
      {#if options.downloadMB}<p class="hint">From huggingface.co, once.</p>{/if}
      {#if live?.downloadFailed}<p class="error" role="alert">{live.downloadFailed}</p>{/if}
    {/if}
    <label class="row">
      <span>Keep the audio once transcribed</span>
      <input type="checkbox" checked={options.choice.keepAudio} onchange={(e) => save({ keepAudio: e.currentTarget.checked })} />
    </label>
    <p class="hint">
      {options.choice.keepAudio
        ? 'It stays on this Mac. Turning this off deletes the audio of every transcribed meeting.'
        : 'The audio of a meeting is deleted as soon as its transcript is ready.'}
    </p>
  {:else if options}
    <p class="hint">No speech recognition is available in this build of Greenhouse.</p>
  {/if}
  <label class="row">
    <span>Then have Claude write the minutes</span>
    <input type="checkbox" checked={minutes} onchange={(e) => onminutes(e.currentTarget.checked)} />
  </label>
  <p class="hint">
    {minutes ? 'Each transcript is sent to Anthropic' : 'Nothing is sent unless you ask for the minutes of a meeting'}, through your own Claude Code.
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  h3 { margin: 0 0 4px; font-size: 13px; }
  section { padding: 12px 0 14px; border-top: 1px solid var(--line); }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 34px; }
  .hint { margin: 2px 0 4px; font-size: 11px; color: var(--text-soft); }
  .error { color: var(--sun); }
</style>
