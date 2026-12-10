<!-- A button that uses the default language, and an arrow to choose another one. -->
<script lang="ts">
  import { TranscriptService, type TranscribeOptions } from '../api'
  import { engineLabel, LANGUAGES } from '../format'

  let { label, hint, onpick }: { label: string; hint: string; onpick: (language: string) => Promise<unknown> } = $props()

  let options = $state<TranscribeOptions>()
  let open = $state(false)
  let busy = $state(false)

  let languages = $derived(LANGUAGES.filter((l) => options?.choice.engines?.[l.id]))

  async function toggle() {
    open = !open
    if (open) options = await TranscriptService.Options().catch(() => undefined)
  }

  async function pick(language: string) {
    busy = true
    try {
      await onpick(language)
      open = false
    } finally {
      busy = false
    }
  }
</script>

<div class="language">
  <span class="split">
    <button onclick={() => pick('')} disabled={busy}>{label}</button>
    <button class="arrow" onclick={toggle} disabled={busy} aria-expanded={open} aria-label="{hint}…" title="{hint}…">▾</button>
  </span>
  {#if open}
    <div class="choices" role="group" aria-label={hint}>
      {#each languages as l (l.id)}
        <button onclick={() => pick(l.id)} disabled={busy} title="With {engineLabel(options!.choice.engines![l.id]!)}">
          {l.label}{#if l.id === options?.choice.language}<span class="faint">{' · default'}</span>{/if}
        </button>
      {:else}
        {#if options}<span class="muted">No speech recognition is available.</span>{/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .split { display: inline-flex; }
  .split button { padding: 1px 12px; border-radius: 7px 0 0 7px; }
  .split .arrow { padding: 1px 7px; border-left: 0; border-radius: 0 7px 7px 0; }
  .choices { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 6px; }
  .choices button { padding: 1px 8px; }
</style>
