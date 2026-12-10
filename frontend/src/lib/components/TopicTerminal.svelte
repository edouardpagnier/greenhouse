<!-- The topic's Claude Code terminal. The xterm view itself lives in
     terminals.svelte.ts and survives topic switches. -->
<script lang="ts">
  import type { Snippet } from 'svelte'
  import { terminals } from '../terminals.svelte'

  let { topicId, hasSession, folder }: { topicId: string; hasSession: boolean; folder?: Snippet } = $props()

  let container: HTMLDivElement
  let term = $derived(terminals.get(topicId))

  $effect(() => {
    const t = term
    t.mount(container)
    void t.sync().then(() => {
      if (t.running) t.focus()
    })
    const ro = new ResizeObserver(() => t.fit())
    ro.observe(container)
    return () => {
      ro.disconnect()
      t.element.remove()
    }
  })

  const startLabel = $derived(term.started || hasSession ? 'Resume Claude session' : 'Start Claude')
</script>

<div class="terminal">
  <div class="bar">
    <h2>Claude</h2>
    <div class="folder">{@render folder?.()}</div>
    {#if term.running}
      <button onclick={() => term.stop()} disabled={term.busy} title="End the Claude Code process. The conversation can be resumed.">End session</button>
    {/if}
  </div>
  <div class="screen">
    <div class="host" bind:this={container}></div>
    {#if !term.running}
      <div class="overlay">
        {#if term.started}
          <p>The session ended{term.exitCode > 0 && term.exitCode !== 129 ? ` (exit ${term.exitCode})` : ''}. The conversation is kept.</p>
        {/if}
        <button class="primary" onclick={() => term.start()} disabled={term.busy}>
          {term.busy ? 'Starting…' : startLabel}
        </button>
        {#if term.error}<p class="error">{term.error}</p>{/if}
      </div>
    {/if}
  </div>
</div>

<style>
  .terminal { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .bar { display: flex; align-items: center; gap: 12px; min-height: 40px; padding: 0 16px 6px 20px; }
  h2 { margin: 0; font-size: 17px; font-weight: 600; }
  .folder { flex: 1; min-width: 0; display: flex; }
  .bar > button { background: var(--cell); border-color: transparent; color: inherit; }
  .bar > button:hover { background: var(--cell-hover); }
  .screen { flex: 1; position: relative; min-height: 0; }
  .host { position: absolute; inset: 4px 4px 10px 20px; }
  .screen :global(.xterm-host) { height: 100%; width: 100%; }
  .screen :global(.xterm) { height: 100%; }
  .screen :global(.xterm-viewport) { background: none !important; } /* black around the last line */
  .overlay { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; background: color-mix(in srgb, var(--pane) 75%, transparent); z-index: 5; }
  .overlay p { margin: 0; }
  .overlay button { padding: 10px 20px; border-radius: 10px; font-size: 15px; font-weight: 600; }
  .error { color: var(--sun); max-width: 80%; text-align: center; user-select: text; -webkit-user-select: text; }
</style>
