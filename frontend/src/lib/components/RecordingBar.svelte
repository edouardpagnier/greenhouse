<!-- Shown in every window for as long as a meeting is being recorded. -->
<script lang="ts">
  import { clockTime } from '../format'
  import { meeting } from '../meeting.svelte'
  import LanguageButton from './LanguageButton.svelte'

  let { onopen }: { onopen?: (topicId: string) => void } = $props()

  let s = $derived(meeting.state)
  // Speech is far below the maximum: show decibels, from -60 to 0.
  const width = (level: number) => `${level > 0 ? Math.max(0, Math.min(100, 100 + (100 * Math.log10(level)) / 3)) : 0}%`
</script>

{#snippet level(name: string, value: number)}
  <span class="level" title={name}>{name} <span class="meter"><span style:width={width(value)}></span></span></span>
{/snippet}

{#if s?.recording}
  <div class="bar" role="status" aria-label="Recording">
    <div class="line">
      <span class="dot bud"></span>
      <strong>{clockTime(s.elapsedMs)}</strong>
      {#if onopen}
        <button class="ghost title" onclick={() => onopen(s.topicId)} title="Open the topic">{s.topicTitle}</button>
      {:else}
        <span class="title">{s.topicTitle}</span>
      {/if}
    </div>
    <LanguageButton label="Stop" hint="Stop and transcribe in" onpick={(l) => meeting.stop(l)} />
    <div class="line">
      {@render level(s.mode === 'call' ? 'You' : 'Room', s.micLevel)}
      {#if s.mode === 'call'}{@render level('Others', s.systemLevel)}{/if}
    </div>
    {#if s.micSilent}
      <p>The microphone gives no sound. Check that it is not muted, and that Greenhouse may use it in System Settings.</p>
    {/if}
    {#if s.systemSilent}
      <p>
        Nothing heard from the Mac yet. If the others are talking, check Privacy &amp; Security, Screen &amp; System
        Audio Recording in System Settings.
      </p>
    {/if}
  </div>
{:else if s?.failed}
  <div class="bar" role="alert"><p>{s.failed}</p></div>
{/if}

<style>
  .bar { padding: 6px 10px; background: var(--bud-soft); border-radius: var(--radius); font-size: 12px; }
  .line { display: flex; align-items: center; gap: 8px; min-height: 22px; }
  .title { flex: 1; min-width: 0; padding: 0 2px; text-align: left; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .level { flex: 1; display: flex; align-items: center; gap: 6px; color: var(--text-soft); }
  .meter { flex: 1; height: 4px; border-radius: 2px; background: var(--line); overflow: hidden; }
  .meter span { display: block; height: 100%; background: var(--bud); transition: width .3s; }
  strong { font-variant-numeric: tabular-nums; }
  p { margin: 4px 0; color: var(--text); }
</style>
