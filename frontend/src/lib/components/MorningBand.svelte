<!-- The start of the day, above the topics of the day: what Claude noticed,
     and the topic to tackle now. Plain text only: what Claude writes is never
     taken for markup. -->
<script lang="ts">
  import type { TopicView } from '../api'
  import { morning } from '../morning.svelte'
  import { topics } from '../topics.svelte'

  let { day, ids, onopen }: { day: string; ids: string[]; onopen: (t: TopicView) => void } = $props()

  const band = $derived(morning.band && !morning.band.closed && morning.band.day === day ? morning.band : undefined)
  const lines = $derived((band?.lines ?? []).filter((l) => topics.byId(l.topicId)))
  const focus = $derived(morning.focus ?? (band && !morning.focusHidden ? band.focus : undefined))
  const focused = $derived(focus && topics.byId(focus.topicId))
  const showBand = $derived(!!band && (lines.length > 0 || !!band.greeting))
  const showFocus = $derived(morning.choosing || !!morning.focusProblem || !!focused)

  function open(id: string) {
    const t = topics.byId(id)
    if (t) onopen(t)
  }
</script>

{#if morning.writing}
  <div class="band quiet" role="status"><span class="dot"></span>Claude is looking at your day…</div>
{:else if morning.problem}
  <div class="band quiet" role="alert">
    <span class="text">{morning.problem}</span>
    <button class="ghost" onclick={() => morning.retry(day, ids)}>Try again</button>
    <button class="ghost close" aria-label="Close" onclick={() => morning.close()}>×</button>
  </div>
{:else if showBand || showFocus}
  <section class="band" aria-label="Your day">
    {#if showBand}
      <header>
        <p class="greeting">{band?.greeting}</p>
        <button class="ghost close" aria-label="Close the start of the day" title="Until tomorrow" onclick={() => morning.close()}>×</button>
      </header>
      {#if lines.length}
        <ul>
          {#each lines as l (l.topicId)}
            <li><button class="line" onclick={() => open(l.topicId)}>{l.text}</button></li>
          {/each}
        </ul>
      {/if}
    {/if}
    {#if showFocus}
      <div class="focus" aria-live="polite">
        {#if morning.choosing}
          <p class="why"><span class="dot"></span>Claude is choosing…</p>
        {:else if morning.focusProblem}
          <p class="why">{morning.focusProblem}</p>
          <button class="ghost" onclick={() => morning.dismissFocus()}>OK</button>
        {:else if focused && focus}
          <p class="label">Start with</p>
          <p class="title">{focused.title}</p>
          <p class="why">{focus.why}</p>
          <div class="actions">
            <button class="primary" onclick={() => open(focused.id)}>Open</button>
            <button onclick={() => morning.suggest(day, ids, focused.id)}>Something else</button>
            <button class="ghost" onclick={() => morning.dismissFocus()}>Not now</button>
          </div>
        {/if}
      </div>
    {/if}
  </section>
{/if}

<style>
  .band { margin: 0 0 12px; padding: 12px 14px 12px 16px; border-radius: 14px; background: var(--leaf-soft); }
  .quiet { display: flex; align-items: center; gap: 10px; padding: 8px 10px 8px 16px; color: var(--text-soft); }
  .quiet .text { flex: 1; min-width: 0; }
  header { display: flex; align-items: flex-start; gap: 10px; }
  .greeting { flex: 1; margin: 2px 0 6px; font-size: 16px; font-weight: 600; }
  .close { padding: 0 8px; font-size: 18px; line-height: 1.4; color: var(--text-soft); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 2px; }
  .line { width: 100%; padding: 4px 8px 4px 14px; margin-left: -8px; border: 0; border-radius: 8px; background: none; text-align: left; font-size: 15px; line-height: 1.4; position: relative; }
  .line::before { content: ''; position: absolute; left: 3px; top: 12px; width: 5px; height: 5px; border-radius: 50%; background: var(--leaf); }
  .line:hover { background: var(--hover); }
  .focus { margin-top: 10px; padding: 10px 12px; border-radius: 10px; background: var(--bg-elev); box-shadow: inset 0 0 0 1px var(--line); }
  .band > .focus:first-child { margin-top: 0; }
  .label { margin: 0; font-size: 13px; color: var(--text-soft); }
  .title { margin: 0 0 2px; font-size: 17px; font-weight: 700; }
  .why { margin: 0; font-size: 15px; line-height: 1.4; color: var(--text-soft); display: flex; align-items: center; gap: 8px; }
  .actions { display: flex; gap: 6px; margin-top: 8px; }
  .actions button { padding: 5px 12px; border-radius: 8px; font-weight: 600; }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--leaf); animation: pulse 1s ease-in-out infinite alternate; }
  @keyframes pulse { from { opacity: .35; } to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .dot { animation: none; } }
</style>
